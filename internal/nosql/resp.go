package nosql

// Minimal RESP2 client for the Redis browser. This replaces
// github.com/redis/go-redis/v9, whose generated command surface
// cost ~5 MiB of symbol bytes (the single biggest dependency in
// the binary) for the ~20 commands this package actually uses.
// The client is deliberately small: one connection, no pooling,
// no retries, no cluster/sentinel — connections here are
// stateless (dial, run, close) by design. AUTH, SELECT, TLS and
// pipelining (TYPE+TTL per scanned key) are supported.

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// respError is a Redis error reply (-ERR ...). Its message is the
// server text verbatim, so callers can match on it (e.g. the
// KEEPTTL syntax-error fallback in RedisSetString).
type respError string

func (e respError) Error() string { return string(e) }

type respClient struct {
	conn         net.Conn
	r            *bufio.Reader
	readTimeout  time.Duration
	writeTimeout time.Duration
}

func (c *respClient) Close() error { return c.conn.Close() }

// dialRESP connects, applies TLS when configured, then runs the
// AUTH / SELECT / CLIENT SETNAME handshake go-redis performed.
func dialRESP(ctx context.Context, opts *redisConnOptions) (*respClient, error) {
	dialer := &net.Dialer{Timeout: opts.DialTimeout}
	var conn net.Conn
	var err error
	if opts.TLSConfig != nil {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: opts.TLSConfig}
		conn, err = tlsDialer.DialContext(ctx, "tcp", opts.Addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", opts.Addr)
	}
	if err != nil {
		return nil, err
	}
	c := &respClient{
		conn:         conn,
		r:            bufio.NewReader(conn),
		readTimeout:  opts.ReadTimeout,
		writeTimeout: opts.WriteTimeout,
	}
	if opts.Password != "" {
		args := []string{"AUTH"}
		if opts.Username != "" {
			args = append(args, opts.Username)
		}
		args = append(args, opts.Password)
		if _, err := c.do(ctx, args...); err != nil {
			conn.Close()
			return nil, err
		}
	}
	if opts.DB != 0 {
		if _, err := c.do(ctx, "SELECT", strconv.Itoa(opts.DB)); err != nil {
			conn.Close()
			return nil, err
		}
	}
	// Best effort, like go-redis: a server that rejects SETNAME
	// (old version, restricted ACL) is still usable.
	_, _ = c.do(ctx, "CLIENT", "SETNAME", "db-quick-browser")
	return c, nil
}

func (c *respClient) setDeadline(ctx context.Context, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = c.conn.SetDeadline(deadline)
}

// do sends one command and reads its reply. Error replies come
// back as respError; a nil bulk/array reply is (nil, nil).
func (c *respClient) do(ctx context.Context, args ...string) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.setDeadline(ctx, c.writeTimeout)
	if err := writeRESPCommand(c.conn, args); err != nil {
		return nil, err
	}
	c.setDeadline(ctx, c.readTimeout)
	return c.readReply()
}

// pipeline sends all commands in one write and reads one reply
// per command. Per-command error replies are returned in place
// as respError values; only transport failures return an error.
func (c *respClient) pipeline(ctx context.Context, cmds [][]string) ([]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var buf strings.Builder
	for _, cmd := range cmds {
		writeRESPCommand(&buf, cmd)
	}
	c.setDeadline(ctx, c.writeTimeout)
	if _, err := io.WriteString(c.conn, buf.String()); err != nil {
		return nil, err
	}
	c.setDeadline(ctx, c.readTimeout)
	replies := make([]any, len(cmds))
	for i := range cmds {
		reply, err := c.readReply()
		if err != nil {
			var rerr respError
			if errors.As(err, &rerr) {
				replies[i] = rerr
				continue
			}
			return nil, err
		}
		replies[i] = reply
	}
	return replies, nil
}

func writeRESPCommand(w io.Writer, args []string) error {
	var buf strings.Builder
	fmt.Fprintf(&buf, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(&buf, "$%d\r\n%s\r\n", len(arg), arg)
	}
	_, err := io.WriteString(w, buf.String())
	return err
}

// readReply parses one RESP2 reply: simple string, error,
// integer, bulk string or (nested) array. Bulk strings return
// as string, integers as int64, arrays as []any.
func (c *respClient) readReply() (any, error) {
	line, err := c.readLine()
	if err != nil {
		return nil, err
	}
	if line == "" {
		return nil, fmt.Errorf("redis: empty reply")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return nil, respError(line[1:])
	case ':':
		n, err := strconv.ParseInt(line[1:], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("redis: bad integer reply %q", line)
		}
		return n, nil
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, fmt.Errorf("redis: bad bulk reply %q", line)
		}
		if n < 0 {
			return nil, nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(c.r, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, fmt.Errorf("redis: bad array reply %q", line)
		}
		if n < 0 {
			return nil, nil
		}
		items := make([]any, n)
		for i := range items {
			item, err := c.readReply()
			if err != nil {
				var rerr respError
				if errors.As(err, &rerr) {
					items[i] = rerr
					continue
				}
				return nil, err
			}
			items[i] = item
		}
		return items, nil
	default:
		return nil, fmt.Errorf("redis: unexpected reply %q", line)
	}
}

func (c *respClient) readLine() (string, error) {
	line, err := c.r.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), nil
}

// Reply coercion helpers. Redis is loosely typed (SCAN cursors
// arrive as bulk strings, scores as bulk strings, counts as
// integers), so each caller states the shape it expects.

func respString(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return x, nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case nil:
		return "", nil
	case respError:
		return "", x
	default:
		return "", fmt.Errorf("redis: unexpected reply type %T", v)
	}
}

func respInt(v any) (int64, error) {
	switch x := v.(type) {
	case int64:
		return x, nil
	case string:
		return strconv.ParseInt(x, 10, 64)
	case nil:
		return 0, nil
	case respError:
		return 0, x
	default:
		return 0, fmt.Errorf("redis: unexpected reply type %T", v)
	}
}

func respArray(v any) ([]any, error) {
	switch x := v.(type) {
	case []any:
		return x, nil
	case nil:
		return nil, nil
	case respError:
		return nil, x
	default:
		return nil, fmt.Errorf("redis: unexpected reply type %T", v)
	}
}

func respStrings(v any) ([]string, error) {
	items, err := respArray(v)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(items))
	for i, item := range items {
		s, err := respString(item)
		if err != nil {
			return nil, err
		}
		out[i] = s
	}
	return out, nil
}
