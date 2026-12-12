package nosql

// Fake RESP server tests for the hand-rolled client that
// replaced go-redis: handshake (AUTH/SELECT/SETNAME), scan +
// pipelined TYPE/TTL, typed value reads, the KEEPTTL syntax
// fallback, and error replies.

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"dbquickbrowser/internal/model"
)

type fakeRedis struct {
	ln       net.Listener
	mu       sync.Mutex
	commands [][]string
	handler  func(args []string) string
}

func startFakeRedis(t *testing.T, handler func(args []string) string) *fakeRedis {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeRedis{ln: ln, handler: handler}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(conn)
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return f
}

func (f *fakeRedis) serve(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	for {
		args, err := readRESPCommand(r)
		if err != nil {
			return
		}
		f.mu.Lock()
		f.commands = append(f.commands, args)
		f.mu.Unlock()
		if _, err := conn.Write([]byte(f.handler(args))); err != nil {
			return
		}
	}
}

func readRESPCommand(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if !strings.HasPrefix(line, "*") {
		return nil, fmt.Errorf("bad command header %q", line)
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return nil, err
	}
	args := make([]string, n)
	for i := range args {
		header, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		size, err := strconv.Atoi(strings.TrimRight(header, "\r\n")[1:])
		if err != nil {
			return nil, err
		}
		buf := make([]byte, size+2)
		total := 0
		for total < len(buf) {
			m, err := r.Read(buf[total:])
			if err != nil {
				return nil, err
			}
			total += m
		}
		args[i] = string(buf[:size])
	}
	return args, nil
}

func (f *fakeRedis) profile() model.Profile {
	host, portText, _ := net.SplitHostPort(f.ln.Addr().String())
	port, _ := strconv.Atoi(portText)
	return model.Profile{
		Driver: "redis", Host: host, Port: port, Database: "2",
		Username: "app", TLSMode: "disable",
		ConnectTimeoutSec: 5, QueryTimeoutSec: 5,
	}
}

func (f *fakeRedis) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var names []string
	for _, cmd := range f.commands {
		names = append(names, strings.Join(cmd, " "))
	}
	return names
}

func bulk(s string) string { return fmt.Sprintf("$%d\r\n%s\r\n", len(s), s) }

func TestRESPClientAgainstFakeServer(t *testing.T) {
	fake := startFakeRedis(t, func(args []string) string {
		switch strings.ToUpper(args[0]) {
		case "AUTH", "SELECT", "CLIENT", "SET":
			return "+OK\r\n"
		case "PING":
			return "+PONG\r\n"
		case "INFO":
			return bulk("# Server\r\nredis_version:7.2.4\r\n")
		case "SCAN":
			return "*2\r\n" + bulk("0") + "*2\r\n" + bulk("greeting") + bulk("scores")
		case "TYPE":
			if args[1] == "scores" {
				return "+zset\r\n"
			}
			return "+string\r\n"
		case "TTL":
			return ":90\r\n"
		case "STRLEN":
			return ":5\r\n"
		case "GETRANGE":
			return bulk("hello")
		case "ZCARD":
			return ":2\r\n"
		case "ZRANGE":
			return "*4\r\n" + bulk("aye") + bulk("1.5") + bulk("bo") + bulk("2")
		case "DEL":
			return ":1\r\n"
		case "EXPIRE", "PERSIST":
			return ":1\r\n"
		}
		return "-ERR unknown command\r\n"
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	profile := fake.profile()

	version, err := RedisPing(ctx, profile, "secret")
	if err != nil || version != "Redis 7.2.4" {
		t.Fatalf("ping = %q, %v", version, err)
	}

	scan, err := RedisScan(ctx, profile, "secret", "*", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.Keys) != 2 || scan.Keys[0].Key != "greeting" ||
		scan.Keys[0].Type != "string" || scan.Keys[0].TTLSeconds != 90 ||
		scan.Keys[1].Type != "zset" || scan.Database != 2 {
		t.Fatalf("scan = %+v", scan)
	}

	detail, err := RedisGetKey(ctx, profile, "secret", "greeting")
	if err != nil || detail.Value != "hello" || detail.Size != 5 || detail.TTLSeconds != 90 {
		t.Fatalf("detail = %+v, %v", detail, err)
	}

	zdetail, err := RedisGetKey(ctx, profile, "secret", "scores")
	if err != nil || len(zdetail.Entries) != 2 ||
		zdetail.Entries[0].Field != "aye" || zdetail.Entries[0].Score != 1.5 ||
		zdetail.Entries[1].Score != 2 {
		t.Fatalf("zdetail = %+v, %v", zdetail, err)
	}

	if _, err := RedisSetString(ctx, profile, "secret", "greeting", "hi"); err != nil {
		t.Fatal(err)
	}
	if res, err := RedisDeleteKey(ctx, profile, "secret", "greeting"); err != nil || res.Affected != 1 {
		t.Fatalf("delete = %+v, %v", res, err)
	}
	if res, err := RedisSetTTL(ctx, profile, "secret", "greeting", 60); err != nil || res.Affected != 1 {
		t.Fatalf("ttl = %+v, %v", res, err)
	}
	if res, err := RedisSetTTL(ctx, profile, "secret", "greeting", 0); err != nil || res.Affected != 1 {
		t.Fatalf("persist = %+v, %v", res, err)
	}

	// Handshake order on every connection: AUTH (user+pass),
	// SELECT 2, CLIENT SETNAME — then the actual command.
	seen := fake.seen()
	joined := strings.Join(seen, " | ")
	for _, want := range []string{
		"AUTH app secret", "SELECT 2", "CLIENT SETNAME db-quick-browser",
		"PING", "INFO server", "SCAN 0 MATCH * COUNT 100",
		"TYPE greeting", "TTL greeting", "SET greeting hi KEEPTTL",
		"DEL greeting", "EXPIRE greeting 60", "PERSIST greeting",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing command %q in %s", want, joined)
		}
	}
	if len(seen) < 3 || seen[0] != "AUTH app secret" || seen[1] != "SELECT 2" {
		t.Errorf("handshake order = %v", seen[:min(3, len(seen))])
	}
}

func TestRESPKeepTTLSyntaxFallbackAndErrors(t *testing.T) {
	fake := startFakeRedis(t, func(args []string) string {
		switch strings.ToUpper(args[0]) {
		case "AUTH":
			return "-WRONGPASS invalid username-password pair\r\n"
		case "SET":
			if len(args) > 3 {
				return "-ERR syntax error\r\n"
			}
			return "+OK\r\n"
		}
		return "+OK\r\n"
	})
	ctx := context.Background()

	// Wrong password surfaces the server error verbatim.
	if _, err := RedisPing(ctx, fake.profile(), "bad"); err == nil ||
		!strings.Contains(err.Error(), "WRONGPASS") {
		t.Fatalf("auth error = %v", err)
	}

	// No password in profile: no AUTH; KEEPTTL syntax error
	// falls back to plain SET.
	profile := fake.profile()
	profile.Database = ""
	profile.Username = ""
	if _, err := RedisSetString(ctx, profile, "", "k", "v"); err != nil {
		t.Fatal(err)
	}
	seen := fake.seen()
	joined := strings.Join(seen, " | ")
	if !strings.Contains(joined, "SET k v KEEPTTL") ||
		!strings.HasSuffix(joined, "SET k v") {
		t.Fatalf("fallback commands = %s", joined)
	}
}
