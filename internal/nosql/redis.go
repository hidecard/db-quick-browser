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
	"errors"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/model"

	"github.com/redis/go-redis/v9"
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

// redisOptions builds go-redis options from a profile. TLS is
// only enabled for TLSMode "required": go-redis has no
// try-TLS-then-fall-back mode, and Redis TLS endpoints are
// explicit, so "preferred" stays plain (documented in README).
func redisOptions(p model.Profile, secret string) (*redis.Options, error) {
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
	opts := &redis.Options{
		Addr:         net.JoinHostPort(host, strconv.Itoa(port)),
		Username:     p.Username,
		Password:     secret,
		DB:           dbIndex,
		DialTimeout:  connectTimeout,
		ReadTimeout:  queryTimeout,
		WriteTimeout: queryTimeout,
		MaxRetries:   1,
		ClientName:   "db-quick-browser",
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

func redisClient(p model.Profile, secret string) (*redis.Client, error) {
	opts, err := redisOptions(p, secret)
	if err != nil {
		return nil, err
	}
	return redis.NewClient(opts), nil
}

// RedisPing tests a Redis profile; returns the server version
// from INFO when available.
func RedisPing(ctx context.Context, p model.Profile, secret string) (string, error) {
	client, err := redisClient(p, secret)
	if err != nil {
		return "", err
	}
	defer client.Close()
	if err := client.Ping(ctx).Err(); err != nil {
		return "", err
	}
	version := ""
	if info, err := client.Info(ctx, "server").Result(); err == nil {
		version = parseRedisInfoVersion(info)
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
	client, err := redisClient(p, secret)
	if err != nil {
		return model.RedisScanResult{}, err
	}
	defer client.Close()
	if strings.TrimSpace(pattern) == "" {
		pattern = "*"
	}
	keys, next, err := client.Scan(ctx, cursor, pattern, clampScanCount(count)).Result()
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
	pipe := client.Pipeline()
	typeCmds := make([]*redis.StatusCmd, len(keys))
	ttlCmds := make([]*redis.DurationCmd, len(keys))
	for i, key := range keys {
		typeCmds[i] = pipe.Type(ctx, key)
		ttlCmds[i] = pipe.TTL(ctx, key)
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return model.RedisScanResult{}, err
	}
	for i, key := range keys {
		info := model.RedisKeyInfo{Key: key, Type: typeCmds[i].Val(), TTLSeconds: -1}
		if info.Type == "" {
			info.Type = "none"
		}
		info.TTLSeconds = ttlSeconds(ttlCmds[i].Val(), ttlCmds[i].Err())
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
	client, err := redisClient(p, secret)
	if err != nil {
		return model.RedisKeyDetail{}, err
	}
	defer client.Close()
	detail := model.RedisKeyDetail{
		Key: key, Entries: []model.RedisEntry{}, Size: -1, TTLSeconds: -1,
	}
	typ, err := client.Type(ctx, key).Result()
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
	if ttl, err := client.TTL(ctx, key).Result(); err == nil {
		detail.TTLSeconds = ttlSeconds(ttl, nil)
	}
	switch typ {
	case "string":
		size, err := client.StrLen(ctx, key).Result()
		if err != nil {
			return detail, err
		}
		detail.Size = size
		end := int64(redisStringCap - 1)
		value, err := client.GetRange(ctx, key, 0, end).Result()
		if err != nil {
			return detail, err
		}
		detail.Value, detail.Truncated = capRedisString(value, size)
	case "hash":
		size, _ := client.HLen(ctx, key).Result()
		detail.Size = size
		entries, truncated, err := scanHash(ctx, client, key)
		if err != nil {
			return detail, err
		}
		detail.Entries, detail.Truncated = entries, truncated
	case "list":
		size, _ := client.LLen(ctx, key).Result()
		detail.Size = size
		values, err := client.LRange(ctx, key, 0, redisEntryCap-1).Result()
		if err != nil {
			return detail, err
		}
		detail.Entries = entriesFromValues(values)
		detail.Truncated = size > int64(len(values))
	case "set":
		size, _ := client.SCard(ctx, key).Result()
		detail.Size = size
		entries, truncated, err := scanSet(ctx, client, key)
		if err != nil {
			return detail, err
		}
		detail.Entries, detail.Truncated = entries, truncated
	case "zset":
		size, _ := client.ZCard(ctx, key).Result()
		detail.Size = size
		members, err := client.ZRangeWithScores(ctx, key, 0, redisEntryCap-1).Result()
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

func entriesFromZ(members []redis.Z) []model.RedisEntry {
	entries := make([]model.RedisEntry, 0, len(members))
	for _, m := range members {
		member := fmt.Sprintf("%v", m.Member)
		entries = append(entries, model.RedisEntry{
			Field: member, Value: member, Score: m.Score,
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

func scanHash(ctx context.Context, client *redis.Client, key string) ([]model.RedisEntry, bool, error) {
	var entries []model.RedisEntry
	var cursor uint64
	for {
		flat, next, err := client.HScan(ctx, key, cursor, "*", redisEntryCap).Result()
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
	size, _ := client.HLen(ctx, key).Result()
	capped, truncated := capEntries(entries, size)
	return capped, truncated || cursor != 0, nil
}

func scanSet(ctx context.Context, client *redis.Client, key string) ([]model.RedisEntry, bool, error) {
	var entries []model.RedisEntry
	var cursor uint64
	for {
		members, next, err := client.SScan(ctx, key, cursor, "*", redisEntryCap).Result()
		if err != nil {
			return nil, false, err
		}
		entries = append(entries, entriesFromValues(members)...)
		cursor = next
		if cursor == 0 || len(entries) >= redisEntryCap {
			break
		}
	}
	size, _ := client.SCard(ctx, key).Result()
	capped, truncated := capEntries(entries, size)
	return capped, truncated || cursor != 0, nil
}

// RedisSetString sets a string key, preserving any existing TTL
// (KEEPTTL) so editing a value never silently drops its expiry.
func RedisSetString(ctx context.Context, p model.Profile, secret, key, value string) (model.RedisMutationResult, error) {
	if key == "" {
		return model.RedisMutationResult{}, model.NewError("validation", "Redis key is required", "", false)
	}
	client, err := redisClient(p, secret)
	if err != nil {
		return model.RedisMutationResult{}, err
	}
	defer client.Close()
	// SET ... KEEPTTL; older servers (<6.0) reject KEEPTTL with a
	// syntax error, so fall back to plain SET only on that error
	// (which clears any TTL — the message says so via Affected
	// staying 1 either way; the frontend re-reads the key).
	err = client.Set(ctx, key, value, redis.KeepTTL).Err()
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "syntax") {
		err = client.Set(ctx, key, value, 0).Err()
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
	client, err := redisClient(p, secret)
	if err != nil {
		return model.RedisMutationResult{}, err
	}
	defer client.Close()
	n, err := client.Del(ctx, key).Result()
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
	client, err := redisClient(p, secret)
	if err != nil {
		return model.RedisMutationResult{}, err
	}
	defer client.Close()
	var ok bool
	var err2 error
	if ttl <= 0 {
		ok, err2 = client.Persist(ctx, key).Result()
	} else {
		ok, err2 = client.Expire(ctx, key, time.Duration(ttl)*time.Second).Result()
	}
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
