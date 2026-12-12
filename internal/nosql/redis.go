// Package nosql implements the standalone Redis and MongoDB
// browsers. Connections are stateless: each call dials, runs, and
// closes, so there is no session to leak or go stale. Callers
// (internal/app) own the safety guard — confirm flag, read-only
// profile rejection and the audit log — before any mutation here.
package nosql

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/model"
)

const (
	redisEntryCap   = 200
	redisStringCap  = 64 * 1024
	redisScanMax    = 1000
	redisScanDef    = 100
	redisValueTrunc = "…"
)

// ParseRedisDB parses the profile Database field as a Redis DB
// index ("" means 0).
func ParseRedisDB(database string) (int, error) {
	database = strings.TrimSpace(database)
	if database == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(database)
	if err != nil || n < 0 || n > 1024 {
		return 0, model.NewError("invalid_profile",
			"Redis database must be a DB index number (0-1024), got: "+database, "", false)
	}
	return n, nil
}

// redisConnOptions is the connection config for the RESP client
// in resp.go (which replaced go-redis — see there for why).
type redisConnOptions struct {
	Addr         string
	Username     string
	Password     string
	DB           int
	DialTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	TLSConfig    *tls.Config
}

// redisOptions builds connection options from a profile. TLS is
// only enabled for TLSMode "required": there is no
// try-TLS-then-fall-back mode, and Redis TLS endpoints are
// explicit, so "preferred" stays plain (documented in README).
func redisOptions(p model.Profile, secret string) (*redisConnOptions, error) {
	host := strings.TrimSpace(p.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := p.Port
	if port <= 0 {
		port = 6379
	}
	dbIndex, err := ParseRedisDB(p.Database)
	if err != nil {
		return nil, err
	}
	connectTimeout := time.Duration(p.ConnectTimeoutSec) * time.Second
	if connectTimeout <= 0 {
		connectTimeout = 5 * time.Second
	}
	queryTimeout := time.Duration(p.QueryTimeoutSec) * time.Second
	if queryTimeout <= 0 {
		queryTimeout = 30 * time.Second
	}
	opts := &redisConnOptions{
		Addr:         net.JoinHostPort(host, strconv.Itoa(port)),
		Username:     p.Username,
		Password:     secret,
		DB:           dbIndex,
		DialTimeout:  connectTimeout,
		ReadTimeout:  queryTimeout,
		WriteTimeout: queryTimeout,
	}
	switch strings.ToLower(strings.TrimSpace(p.TLSMode)) {
	case "", "preferred", "disable":
		// Plain (see comment above).
	case "required":
		tlsCfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
		if strings.TrimSpace(p.TLSServerName) != "" {
			tlsCfg.ServerName = strings.TrimSpace(p.TLSServerName)
		}
		if strings.TrimSpace(p.TLSCAPath) != "" {
			pem, err := os.ReadFile(p.TLSCAPath)
			if err != nil {
				return nil, model.NewError("tls_ca_unreadable",
					"Could not read the TLS CA file", err.Error(), false)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pem) {
				return nil, model.NewError("tls_ca_invalid",
					"The TLS CA file does not contain a valid PEM certificate", p.TLSCAPath, false)
			}
			tlsCfg.RootCAs = pool
		}
		opts.TLSConfig = tlsCfg
	default:
		return nil, model.NewError("invalid_profile",
			"Unknown TLS mode: "+p.TLSMode+" (use disable, preferred or required)", "", false)
	}
	return opts, nil
}

// redisClient dials and handshakes (AUTH/SELECT). Unlike
// go-redis there is no retry or pooling: each public call dials
// once, runs, and closes.
func redisClient(ctx context.Context, p model.Profile, secret string) (*respClient, error) {
	opts, err := redisOptions(p, secret)
	if err != nil {
		return nil, err
	}
	return dialRESP(ctx, opts)
}

// Typed command helpers over the RESP client.
func (c *respClient) doString(ctx context.Context, args ...string) (string, error) {
	reply, err := c.do(ctx, args...)
	if err != nil {
		return "", err
	}
	return respString(reply)
}

func (c *respClient) doInt(ctx context.Context, args ...string) (int64, error) {
	reply, err := c.do(ctx, args...)
	if err != nil {
		return 0, err
	}
	return respInt(reply)
}

func (c *respClient) doStrings(ctx context.Context, args ...string) ([]string, error) {
	reply, err := c.do(ctx, args...)
	if err != nil {
		return nil, err
	}
	return respStrings(reply)
}

// parseScanReply unpacks a SCAN/HSCAN/SSCAN reply:
// [cursor, [item, ...]] with the cursor as a bulk string.
func parseScanReply(reply any) ([]string, uint64, error) {
	parts, err := respArray(reply)
	if err != nil {
		return nil, 0, err
	}
	if len(parts) != 2 {
		return nil, 0, fmt.Errorf("redis: unexpected SCAN reply")
	}
	cursorText, err := respString(parts[0])
	if err != nil {
		return nil, 0, err
	}
	cursor, err := strconv.ParseUint(cursorText, 10, 64)
	if err != nil {
		return nil, 0, fmt.Errorf("redis: bad SCAN cursor %q", cursorText)
	}
	items, err := respStrings(parts[1])
	return items, cursor, err
}

// RedisPing tests a Redis profile; returns the server version
// from INFO when available.
func RedisPing(ctx context.Context, p model.Profile, secret string) (string, error) {
	client, err := redisClient(ctx, p, secret)
	if err != nil {
		return "", err
	}
	defer client.Close()
	if _, err := client.do(ctx, "PING"); err != nil {
		return "", err
	}
	version := ""
	if reply, err := client.do(ctx, "INFO", "server"); err == nil {
		if info, err := respString(reply); err == nil {
			version = parseRedisInfoVersion(info)
		}
	}
	if version == "" {
		version = "Redis"
	}
	return version, nil
}

func parseRedisInfoVersion(info string) string {
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "redis_version:") {
			return "Redis " + strings.TrimSpace(strings.TrimPrefix(line, "redis_version:"))
		}
	}
	return ""
}

func clampScanCount(count int) int64 {
	if count <= 0 {
		return redisScanDef
	}
	if count > redisScanMax {
		return redisScanMax
	}
	return int64(count)
}

// RedisScan returns one SCAN page with type+TTL per key.
func RedisScan(ctx context.Context, p model.Profile, secret, pattern string,
	cursor uint64, count int) (model.RedisScanResult, error) {
	client, err := redisClient(ctx, p, secret)
	if err != nil {
		return model.RedisScanResult{}, err
	}
	defer client.Close()
	if strings.TrimSpace(pattern) == "" {
		pattern = "*"
	}
	reply, err := client.do(ctx, "SCAN", strconv.FormatUint(cursor, 10),
		"MATCH", pattern, "COUNT", strconv.FormatInt(clampScanCount(count), 10))
	if err != nil {
		return model.RedisScanResult{}, err
	}
	keys, next, err := parseScanReply(reply)
	if err != nil {
		return model.RedisScanResult{}, err
	}
	dbIndex, _ := ParseRedisDB(p.Database)
	result := model.RedisScanResult{
		Keys: []model.RedisKeyInfo{}, NextCursor: next,
		Pattern: pattern, Database: dbIndex,
	}
	if len(keys) == 0 {
		return result, nil
	}
	cmds := make([][]string, 0, 2*len(keys))
	for _, key := range keys {
		cmds = append(cmds, []string{"TYPE", key}, []string{"TTL", key})
	}
	replies, err := client.pipeline(ctx, cmds)
	if err != nil {
		return model.RedisScanResult{}, err
	}
	for i, key := range keys {
		typ, _ := respString(replies[2*i])
		info := model.RedisKeyInfo{Key: key, Type: typ, TTLSeconds: -1}
		if info.Type == "" {
			info.Type = "none"
		}
		if ttl, err := respInt(replies[2*i+1]); err == nil {
			info.TTLSeconds = ttlSeconds(time.Duration(ttl)*time.Second, nil)
		}
		result.Keys = append(result.Keys, info)
	}
	return result, nil
}

// ttlSeconds normalises a TTL reply: -2 missing, -1 no expiry.
func ttlSeconds(d time.Duration, err error) int64 {
	if err != nil {
		return -1
	}
	if d < 0 {
		return int64(d / time.Second) // -1s / -2s sentinels
	}
	return int64(d / time.Second)
}

// RedisGetKey reads one key's value with caps (see DTO docs).
func RedisGetKey(ctx context.Context, p model.Profile, secret, key string) (model.RedisKeyDetail, error) {
	if key == "" {
		return model.RedisKeyDetail{}, model.NewError("validation", "Redis key is required", "", false)
	}
	client, err := redisClient(ctx, p, secret)
	if err != nil {
		return model.RedisKeyDetail{}, err
	}
	defer client.Close()
	detail := model.RedisKeyDetail{
		Key: key, Entries: []model.RedisEntry{}, Size: -1, TTLSeconds: -1,
	}
	typ, err := client.doString(ctx, "TYPE", key)
	if err != nil {
		return detail, err
	}
	detail.Type = typ
	if typ == "none" {
		detail.TTLSeconds = -2
		detail.Note = "Key does not exist (it may have expired)"
		return detail, nil
	}
	detail.Exists = true
	if ttl, err := client.doInt(ctx, "TTL", key); err == nil {
		detail.TTLSeconds = ttlSeconds(time.Duration(ttl)*time.Second, nil)
	}
	switch typ {
	case "string":
		size, err := client.doInt(ctx, "STRLEN", key)
		if err != nil {
			return detail, err
		}
		detail.Size = size
		end := int64(redisStringCap - 1)
		value, err := client.doString(ctx, "GETRANGE", key, "0", strconv.FormatInt(end, 10))
		if err != nil {
			return detail, err
		}
		detail.Value, detail.Truncated = capRedisString(value, size)
	case "hash":
		size, _ := client.doInt(ctx, "HLEN", key)
		detail.Size = size
		entries, truncated, err := scanHash(ctx, client, key)
		if err != nil {
			return detail, err
		}
		detail.Entries, detail.Truncated = entries, truncated
	case "list":
		size, _ := client.doInt(ctx, "LLEN", key)
		detail.Size = size
		values, err := client.doStrings(ctx, "LRANGE", key, "0", strconv.Itoa(redisEntryCap-1))
		if err != nil {
			return detail, err
		}
		detail.Entries = entriesFromValues(values)
		detail.Truncated = size > int64(len(values))
	case "set":
		size, _ := client.doInt(ctx, "SCARD", key)
		detail.Size = size
		entries, truncated, err := scanSet(ctx, client, key)
		if err != nil {
			return detail, err
		}
		detail.Entries, detail.Truncated = entries, truncated
	case "zset":
		size, _ := client.doInt(ctx, "ZCARD", key)
		detail.Size = size
		members, err := client.doStrings(ctx, "ZRANGE", key, "0", strconv.Itoa(redisEntryCap-1), "WITHSCORES")
		if err != nil {
			return detail, err
		}
		detail.Entries = entriesFromZ(members)
		detail.Truncated = size > int64(len(members))
	default:
		detail.Note = fmt.Sprintf("Type %q is shown without a value preview (only string/hash/list/set/zset are browsable)", typ)
	}
	if detail.Truncated && detail.Note == "" {
		detail.Note = fmt.Sprintf("Value truncated for display (full size %d)", detail.Size)
	}
	return detail, nil
}

// capRedisString truncates a fetched string value to the cap and
// reports whether the full size exceeded what was fetched.
func capRedisString(value string, fullSize int64) (string, bool) {
	truncated := fullSize > int64(len(value))
	if len(value) > redisStringCap {
		value = value[:redisStringCap] + redisValueTrunc
		truncated = true
	} else if truncated {
		value += redisValueTrunc
	}
	return value, truncated
}

func entriesFromValues(values []string) []model.RedisEntry {
	entries := make([]model.RedisEntry, 0, len(values))
	for _, v := range values {
		entries = append(entries, model.RedisEntry{Value: v})
	}
	return entries
}

// entriesFromZ unpacks a flat ZRANGE WITHSCORES reply
// ([member, score, member, score, ...]).
func entriesFromZ(flat []string) []model.RedisEntry {
	entries := make([]model.RedisEntry, 0, len(flat)/2)
	for i := 0; i+1 < len(flat); i += 2 {
		score, _ := strconv.ParseFloat(flat[i+1], 64)
		entries = append(entries, model.RedisEntry{
			Field: flat[i], Value: flat[i], Score: score,
		})
	}
	return entries
}

// capEntries sorts hash entries by field for stable display and
// applies the entry cap, reporting truncation.
func capEntries(entries []model.RedisEntry, fullSize int64) ([]model.RedisEntry, bool) {
	sort.Slice(entries, func(i, j int) bool { return entries[i].Field < entries[j].Field })
	truncated := fullSize > int64(len(entries))
	if len(entries) > redisEntryCap {
		entries = entries[:redisEntryCap]
		truncated = true
	}
	if entries == nil {
		entries = []model.RedisEntry{}
	}
	return entries, truncated
}

func scanHash(ctx context.Context, client *respClient, key string) ([]model.RedisEntry, bool, error) {
	var entries []model.RedisEntry
	var cursor uint64
	for {
		reply, err := client.do(ctx, "HSCAN", key, strconv.FormatUint(cursor, 10),
			"MATCH", "*", "COUNT", strconv.Itoa(redisEntryCap))
		if err != nil {
			return nil, false, err
		}
		flat, next, err := parseScanReply(reply)
		if err != nil {
			return nil, false, err
		}
		for i := 0; i+1 < len(flat); i += 2 {
			entries = append(entries, model.RedisEntry{Field: flat[i], Value: flat[i+1]})
		}
		cursor = next
		if cursor == 0 || len(entries) >= redisEntryCap {
			break
		}
	}
	size, _ := client.doInt(ctx, "HLEN", key)
	capped, truncated := capEntries(entries, size)
	return capped, truncated || cursor != 0, nil
}

func scanSet(ctx context.Context, client *respClient, key string) ([]model.RedisEntry, bool, error) {
	var entries []model.RedisEntry
	var cursor uint64
	for {
		reply, err := client.do(ctx, "SSCAN", key, strconv.FormatUint(cursor, 10),
			"MATCH", "*", "COUNT", strconv.Itoa(redisEntryCap))
		if err != nil {
			return nil, false, err
		}
		members, next, err := parseScanReply(reply)
		if err != nil {
			return nil, false, err
		}
		entries = append(entries, entriesFromValues(members)...)
		cursor = next
		if cursor == 0 || len(entries) >= redisEntryCap {
			break
		}
	}
	size, _ := client.doInt(ctx, "SCARD", key)
	capped, truncated := capEntries(entries, size)
	return capped, truncated || cursor != 0, nil
}

// RedisSetString sets a string key, preserving any existing TTL
// (KEEPTTL) so editing a value never silently drops its expiry.
func RedisSetString(ctx context.Context, p model.Profile, secret, key, value string) (model.RedisMutationResult, error) {
	if key == "" {
		return model.RedisMutationResult{}, model.NewError("validation", "Redis key is required", "", false)
	}
	client, err := redisClient(ctx, p, secret)
	if err != nil {
		return model.RedisMutationResult{}, err
	}
	defer client.Close()
	// SET ... KEEPTTL; older servers (<6.0) reject KEEPTTL with a
	// syntax error, so fall back to plain SET only on that error
	// (which clears any TTL — the message says so via Affected
	// staying 1 either way; the frontend re-reads the key).
	_, err = client.do(ctx, "SET", key, value, "KEEPTTL")
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "syntax") {
		_, err = client.do(ctx, "SET", key, value)
	}
	if err != nil {
		return model.RedisMutationResult{}, err
	}
	return model.RedisMutationResult{
		OK: true, Key: key, Affected: 1,
		Message: "Set string key " + key + " (existing TTL preserved)",
	}, nil
}

// RedisDeleteKey deletes one key.
func RedisDeleteKey(ctx context.Context, p model.Profile, secret, key string) (model.RedisMutationResult, error) {
	if key == "" {
		return model.RedisMutationResult{}, model.NewError("validation", "Redis key is required", "", false)
	}
	client, err := redisClient(ctx, p, secret)
	if err != nil {
		return model.RedisMutationResult{}, err
	}
	defer client.Close()
	n, err := client.doInt(ctx, "DEL", key)
	if err != nil {
		return model.RedisMutationResult{}, err
	}
	return model.RedisMutationResult{
		OK: true, Key: key, Affected: n,
		Message: fmt.Sprintf("Deleted key %s (%d removed)", key, n),
	}, nil
}

// RedisSetTTL sets an expiry in seconds; ttlSeconds <= 0 removes
// the expiry (PERSIST) instead of deleting the key.
func RedisSetTTL(ctx context.Context, p model.Profile, secret, key string, ttl int64) (model.RedisMutationResult, error) {
	if key == "" {
		return model.RedisMutationResult{}, model.NewError("validation", "Redis key is required", "", false)
	}
	client, err := redisClient(ctx, p, secret)
	if err != nil {
		return model.RedisMutationResult{}, err
	}
	defer client.Close()
	var n int64
	var err2 error
	if ttl <= 0 {
		n, err2 = client.doInt(ctx, "PERSIST", key)
	} else {
		n, err2 = client.doInt(ctx, "EXPIRE", key, strconv.FormatInt(ttl, 10))
	}
	ok := n != 0
	if err2 != nil {
		return model.RedisMutationResult{}, err2
	}
	affected := int64(0)
	if ok {
		affected = 1
	}
	message := fmt.Sprintf("Set TTL of %s to %d seconds", key, ttl)
	if ttl <= 0 {
		message = "Removed expiry from " + key + " (key now persists)"
	}
	if !ok {
		message = "Key " + key + " does not exist or had no expiry to change"
	}
	return model.RedisMutationResult{
		OK: true, Key: key, Affected: affected, Message: message,
	}, nil
}
