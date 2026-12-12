package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/nosql"
)

// Redis/MongoDB CLI commands (v0.8.0). Read-only by construction:
// get/scan/find/export only — there is no delete/set/insert verb,
// so read-only profiles are fully usable and nothing here can
// mutate. Values reuse internal/nosql, so the desktop caps apply
// (Redis string 64 KiB / 200 entries per key, truncated flagged;
// Mongo find 200 docs, export 10000).

const (
	redisScanDefLimit    = 100
	redisScanMaxLimit    = 10000
	mongoExportDefLimit  = 1000
	mongoExportMaxLimit  = 10000
	mongoFindDefLimit    = 50
	mongoFindMaxLimitCLI = 200
)

// resolveNoSQLProfile resolves --profile and checks the driver and
// SSH (tunnels are not available for NoSQL profiles yet).
func (e *env) resolveNoSQLProfile(ref, driver, cmd string) (model.Profile, string, error) {
	p, err := e.resolveProfile(ref)
	if err != nil {
		return p, "", err
	}
	if !strings.EqualFold(p.Driver, driver) {
		return p, "", guardErr(
			"profile %q is a %s profile — `dbqb %s` needs a %s profile",
			p.Name, strings.ToLower(p.Driver), cmd, driver)
	}
	if p.SSHEnabled {
		return p, "", fmt.Errorf(
			"SSH tunnel is not available for Redis/MongoDB profiles yet")
	}
	return p, e.secretFor(p.SecretRef), nil
}

func nosqlCtx(p model.Profile) (context.Context, context.CancelFunc) {
	timeout := p.QueryTimeoutSec
	if timeout <= 0 {
		timeout = 30
	}
	return context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
}

// --- shaping (pure, unit-tested) ---

// redisDetailExport shapes one key detail for JSON output: the
// value becomes a string (string), object (hash), array
// (list/set) or [{member,score}] (zset); other types keep the
// note. Metadata (type/ttl/size/truncated) rides along.
func redisDetailExport(d model.RedisKeyDetail) map[string]any {
	out := map[string]any{
		"key": d.Key, "type": d.Type, "exists": d.Exists,
		"ttlSeconds": d.TTLSeconds, "size": d.Size,
		"truncated": d.Truncated,
	}
	if d.Note != "" {
		out["note"] = d.Note
	}
	switch d.Type {
	case "string":
		out["value"] = d.Value
	case "hash":
		obj := map[string]string{}
		for _, entry := range d.Entries {
			obj[entry.Field] = entry.Value
		}
		out["value"] = obj
	case "list", "set":
		values := make([]string, len(d.Entries))
		for i, entry := range d.Entries {
			values[i] = entry.Value
		}
		out["value"] = values
	case "zset":
		members := make([]map[string]any, len(d.Entries))
		for i, entry := range d.Entries {
			members[i] = map[string]any{"member": entry.Field, "score": entry.Score}
		}
		out["value"] = members
	}
	return out
}

// mongoDocsRaw embeds extended-JSON document strings as real JSON
// values (not quoted strings) for --format json output.
func mongoDocsRaw(documents []string) []json.RawMessage {
	out := make([]json.RawMessage, len(documents))
	for i, doc := range documents {
		out[i] = json.RawMessage(doc)
	}
	return out
}

// mongoExportText renders an export: json = one array of
// documents, ndjson = one document per line.
func mongoExportText(result model.MongoFindResult, format string) (string, error) {
	switch format {
	case "ndjson":
		var b strings.Builder
		for _, doc := range result.Documents {
			b.WriteString(doc)
			b.WriteByte('\n')
		}
		return b.String(), nil
	case "json":
		raw, err := json.MarshalIndent(mongoDocsRaw(result.Documents), "", "  ")
		if err != nil {
			return "", err
		}
		return string(raw) + "\n", nil
	default:
		return "", usageErr("--format must be json or ndjson")
	}
}

func clampCLILimit(limit, def, max int) int {
	if limit <= 0 {
		return def
	}
	if limit > max {
		return max
	}
	return limit
}

// --- redis ---

func (e *env) cmdRedis(args []string) int {
	usage := commandHelpText["redis"]
	if len(args) == 0 {
		return e.fail(usageErr("expected `dbqb redis get|scan|export`\n%s", usage))
	}
	switch args[0] {
	case "get":
		return e.cmdRedisGet(args[1:])
	case "scan":
		return e.cmdRedisScan(args[1:])
	case "export":
		return e.cmdRedisExport(args[1:])
	case "--help", "-h", "help":
		fmt.Fprint(e.stdout, usage)
		return exitOK
	default:
		return e.fail(usageErr(
			"unknown redis command %q — dbqb redis is read-only (get, scan, export; no delete/set)\n%s",
			args[0], usage))
	}
}

func (e *env) cmdRedisGet(args []string) int {
	usage := commandHelpText["redis"]
	cf := e.newFlags("redis get")
	profileRef := cf.fs.String("profile", "", "profile id or name")
	format := cf.fs.String("format", "table", "table|json")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if err := requireProfileFlag(*profileRef, usage); err != nil {
		return e.fail(err)
	}
	if *format != "table" && *format != "json" {
		return e.fail(usageErr("--format must be table or json\n%s", usage))
	}
	if len(pos) != 1 {
		return e.fail(usageErr("expected exactly one key\n%s", usage))
	}
	p, secret, err := e.resolveNoSQLProfile(*profileRef, "redis", "redis")
	if err != nil {
		return e.fail(err)
	}
	ctx, cancel := nosqlCtx(p)
	defer cancel()
	detail, err := nosql.RedisGetKey(ctx, p, secret, pos[0])
	if err != nil {
		return e.fail(err)
	}
	_ = e.store.TouchProfile(p.ID)
	if *format == "json" {
		if err := writeJSON(e.stdout, redisDetailExport(detail)); err != nil {
			return e.fail(err)
		}
		return exitOK
	}
	writeRedisDetailTable(e, detail)
	return exitOK
}

func writeRedisDetailTable(e *env, d model.RedisKeyDetail) {
	if !d.Exists {
		fmt.Fprintf(e.stdout, "%s: (missing) %s\n", d.Key, d.Note)
		return
	}
	ttl := "no expiry"
	if d.TTLSeconds >= 0 {
		ttl = strconv.FormatInt(d.TTLSeconds, 10) + "s"
	}
	fmt.Fprintf(e.stdout, "%s (%s, size %d, TTL %s)\n", d.Key, d.Type, d.Size, ttl)
	switch d.Type {
	case "string":
		fmt.Fprintln(e.stdout, d.Value)
	case "hash":
		rows := make([][]string, len(d.Entries))
		for i, entry := range d.Entries {
			rows[i] = []string{entry.Field, entry.Value}
		}
		writeTable(e.stdout, []string{"FIELD", "VALUE"}, rows)
	case "zset":
		rows := make([][]string, len(d.Entries))
		for i, entry := range d.Entries {
			rows[i] = []string{entry.Field,
				strconv.FormatFloat(entry.Score, 'g', -1, 64)}
		}
		writeTable(e.stdout, []string{"MEMBER", "SCORE"}, rows)
	case "list", "set":
		for i, entry := range d.Entries {
			fmt.Fprintf(e.stdout, "%d) %s\n", i, entry.Value)
		}
	default:
		if d.Note != "" {
			fmt.Fprintln(e.stdout, d.Note)
		}
	}
	if d.Truncated {
		fmt.Fprintf(e.stdout, "(truncated for display — full size %d; use --format json for the capped value)\n", d.Size)
	}
}

// scanRedisKeys iterates SCAN cursors until limit keys (deduped)
// or the scan completes. truncated = more keys may exist.
func scanRedisKeys(ctx context.Context, p model.Profile, secret, pattern string,
	limit int) ([]model.RedisKeyInfo, bool, error) {
	seen := map[string]bool{}
	keys := []model.RedisKeyInfo{}
	var cursor uint64
	for {
		count := limit - len(keys)
		if count > 1000 {
			count = 1000
		}
		if count <= 0 {
			return keys, true, nil
		}
		page, err := nosql.RedisScan(ctx, p, secret, pattern, cursor, count)
		if err != nil {
			return nil, false, err
		}
		for _, key := range page.Keys {
			if seen[key.Key] {
				continue
			}
			seen[key.Key] = true
			keys = append(keys, key)
			if len(keys) >= limit {
				return keys, page.NextCursor != 0 || len(page.Keys) > 0, nil
			}
		}
		cursor = page.NextCursor
		if cursor == 0 {
			return keys, false, nil
		}
	}
}

func (e *env) cmdRedisScan(args []string) int {
	usage := commandHelpText["redis"]
	cf := e.newFlags("redis scan")
	profileRef := cf.fs.String("profile", "", "profile id or name")
	format := cf.fs.String("format", "table", "table|json")
	pattern := cf.fs.String("pattern", "*", "key pattern")
	limit := cf.fs.Int("limit", redisScanDefLimit, "max keys")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if len(pos) == 1 && *pattern == "*" {
		*pattern = pos[0] // positional pattern convenience
	} else if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q (use --pattern)\n%s", pos[0], usage))
	}
	if err := requireProfileFlag(*profileRef, usage); err != nil {
		return e.fail(err)
	}
	if *format != "table" && *format != "json" {
		return e.fail(usageErr("--format must be table or json\n%s", usage))
	}
	if *limit < 0 {
		return e.fail(usageErr("--limit must be positive\n%s", usage))
	}
	p, secret, err := e.resolveNoSQLProfile(*profileRef, "redis", "redis")
	if err != nil {
		return e.fail(err)
	}
	effective := clampCLILimit(*limit, redisScanDefLimit, redisScanMaxLimit)
	ctx, cancel := nosqlCtx(p)
	defer cancel()
	keys, truncated, err := scanRedisKeys(ctx, p, secret, *pattern, effective)
	if err != nil {
		return e.fail(err)
	}
	_ = e.store.TouchProfile(p.ID)
	sort.Slice(keys, func(i, j int) bool { return keys[i].Key < keys[j].Key })
	if *format == "json" {
		dbIndex, _ := nosql.ParseRedisDB(p.Database)
		if err := writeJSON(e.stdout, map[string]any{
			"pattern": *pattern, "database": dbIndex, "count": len(keys),
			"limit": effective, "truncated": truncated, "keys": keys,
		}); err != nil {
			return e.fail(err)
		}
		return exitOK
	}
	rows := make([][]string, len(keys))
	for i, key := range keys {
		ttl := "-"
		if key.TTLSeconds >= 0 {
			ttl = strconv.FormatInt(key.TTLSeconds, 10) + "s"
		}
		rows[i] = []string{key.Key, key.Type, ttl}
	}
	writeTable(e.stdout, []string{"KEY", "TYPE", "TTL"}, rows)
	fmt.Fprintf(e.stdout, "(%d keys matching %q%s)\n", len(keys), *pattern,
		map[bool]string{true: ", truncated at --limit " + strconv.Itoa(effective), false: ""}[truncated])
	return exitOK
}

func (e *env) cmdRedisExport(args []string) int {
	usage := commandHelpText["redis"]
	cf := e.newFlags("redis export")
	profileRef := cf.fs.String("profile", "", "profile id or name")
	format := cf.fs.String("format", "json", "json")
	pattern := cf.fs.String("pattern", "*", "key pattern")
	limit := cf.fs.Int("limit", redisScanDefLimit, "max keys")
	out := cf.fs.String("out", "", "output file (default: stdout)")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q (use --pattern)\n%s", pos[0], usage))
	}
	if err := requireProfileFlag(*profileRef, usage); err != nil {
		return e.fail(err)
	}
	if *format != "json" {
		return e.fail(usageErr("--format must be json for redis export\n%s", usage))
	}
	if *limit < 0 {
		return e.fail(usageErr("--limit must be positive\n%s", usage))
	}
	p, secret, err := e.resolveNoSQLProfile(*profileRef, "redis", "redis")
	if err != nil {
		return e.fail(err)
	}
	effective := clampCLILimit(*limit, redisScanDefLimit, redisScanMaxLimit)
	ctx, cancel := nosqlCtx(p)
	defer cancel()
	keys, truncated, err := scanRedisKeys(ctx, p, secret, *pattern, effective)
	if err != nil {
		return e.fail(err)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].Key < keys[j].Key })
	exported := make([]map[string]any, 0, len(keys))
	anyTruncated := truncated
	for _, key := range keys {
		detail, err := nosql.RedisGetKey(ctx, p, secret, key.Key)
		if err != nil {
			return e.fail(err)
		}
		if detail.Truncated {
			anyTruncated = true
		}
		exported = append(exported, redisDetailExport(detail))
	}
	_ = e.store.TouchProfile(p.ID)
	dbIndex, _ := nosql.ParseRedisDB(p.Database)
	raw, err := json.MarshalIndent(map[string]any{
		"profile": p.Name, "database": dbIndex, "pattern": *pattern,
		"count": len(exported), "limit": effective,
		"truncated": anyTruncated, "keys": exported,
	}, "", "  ")
	if err != nil {
		return e.fail(err)
	}
	summary := fmt.Sprintf("Exported %d Redis keys matching %q (json, %d bytes%s)",
		len(exported), *pattern, len(raw)+1,
		map[bool]string{true: ", truncated — raise --limit or narrow --pattern", false: ""}[anyTruncated])
	if *out != "" && *out != "-" {
		summary += " to " + *out
	}
	if err := e.writeOut(*out, string(raw)+"\n", summary); err != nil {
		return e.fail(err)
	}
	return exitOK
}

// --- mongo ---

func (e *env) cmdMongo(args []string) int {
	usage := commandHelpText["mongo"]
	if len(args) == 0 {
		return e.fail(usageErr("expected `dbqb mongo find|export`\n%s", usage))
	}
	switch args[0] {
	case "find":
		return e.cmdMongoFind(args[1:], false)
	case "export":
		return e.cmdMongoFind(args[1:], true)
	case "--help", "-h", "help":
		fmt.Fprint(e.stdout, usage)
		return exitOK
	default:
		return e.fail(usageErr(
			"unknown mongo command %q — dbqb mongo is read-only (find, export; no insert/update/delete)\n%s",
			args[0], usage))
	}
}

func (e *env) cmdMongoFind(args []string, exportMode bool) int {
	usage := commandHelpText["mongo"]
	name := "mongo find"
	defLimit, maxLimit := mongoFindDefLimit, mongoFindMaxLimitCLI
	if exportMode {
		name = "mongo export"
		defLimit, maxLimit = mongoExportDefLimit, mongoExportMaxLimit
	}
	cf := e.newFlags(name)
	profileRef := cf.fs.String("profile", "", "profile id or name")
	collection := cf.fs.String("collection", "", "collection name")
	filter := cf.fs.String("filter", "", "extended-JSON filter")
	limit := cf.fs.Int("limit", defLimit, "max documents")
	format := cf.fs.String("format", "", "find: table|json|ndjson; export: json|ndjson")
	out := cf.fs.String("out", "", "output file (export; default: stdout)")
	pos, err := e.parse(cf, usage, args)
	if err != nil {
		return e.fail(err)
	}
	if len(pos) == 1 && *collection == "" {
		*collection = pos[0]
	} else if len(pos) > 0 {
		return e.fail(usageErr("unexpected argument %q (use --collection)\n%s", pos[0], usage))
	}
	if err := requireProfileFlag(*profileRef, usage); err != nil {
		return e.fail(err)
	}
	if strings.TrimSpace(*collection) == "" {
		return e.fail(usageErr("--collection is required\n%s", usage))
	}
	if *limit < 0 {
		return e.fail(usageErr("--limit must be positive\n%s", usage))
	}
	if *format == "" {
		if exportMode {
			*format = "json"
		} else {
			*format = "table"
		}
	}
	if exportMode {
		if *format != "json" && *format != "ndjson" {
			return e.fail(usageErr("--format must be json or ndjson for mongo export\n%s", usage))
		}
	} else if *format != "table" && *format != "json" && *format != "ndjson" {
		return e.fail(usageErr("--format must be table, json or ndjson\n%s", usage))
	}
	if !exportMode && *out != "" {
		return e.fail(usageErr("--out is for `dbqb mongo export`\n%s", usage))
	}
	// Validate the filter before connecting (clear usage error).
	if _, err := nosql.ParseMongoJSON(*filter, "Filter", true); err != nil {
		return e.fail(usageErr("%s\n%s", errText(err), usage))
	}
	p, secret, err := e.resolveNoSQLProfile(*profileRef, "mongodb", "mongo")
	if err != nil {
		return e.fail(err)
	}
	effective := clampCLILimit(*limit, defLimit, maxLimit)
	ctx, cancel := nosqlCtx(p)
	defer cancel()
	var result model.MongoFindResult
	if exportMode {
		result, err = nosql.MongoExport(ctx, p, secret, *collection, *filter, effective)
	} else {
		result, err = nosql.MongoFind(ctx, p, secret, *collection, *filter, effective)
	}
	if err != nil {
		return e.fail(err)
	}
	_ = e.store.TouchProfile(p.ID)

	if exportMode {
		text, err := mongoExportText(result, *format)
		if err != nil {
			return e.fail(err)
		}
		summary := fmt.Sprintf("Exported %d documents from %s (%s, %d bytes%s)",
			len(result.Documents), *collection, *format, len(text),
			map[bool]string{true: ", truncated — more documents match; raise --limit or narrow --filter", false: ""}[result.Truncated])
		if *out != "" && *out != "-" {
			summary += " to " + *out
		}
		if err := e.writeOut(*out, text, summary); err != nil {
			return e.fail(err)
		}
		return exitOK
	}
	switch *format {
	case "json":
		if err := writeJSON(e.stdout, map[string]any{
			"collection": result.Collection, "count": result.Count,
			"returned": len(result.Documents), "limit": result.Limit,
			"truncated": result.Truncated,
			"documents": mongoDocsRaw(result.Documents),
		}); err != nil {
			return e.fail(err)
		}
	case "ndjson":
		text, err := mongoExportText(result, "ndjson")
		if err != nil {
			return e.fail(err)
		}
		fmt.Fprint(e.stdout, text)
		fmt.Fprintf(e.stderr, "(%d documents from %s%s)\n",
			len(result.Documents), *collection,
			map[bool]string{true: ", truncated", false: ""}[result.Truncated])
	default: // table: one document per line + summary
		for _, doc := range result.Documents {
			fmt.Fprintln(e.stdout, doc)
		}
		total := ""
		if result.Count >= 0 {
			total = fmt.Sprintf(" of %d matching", result.Count)
		}
		fmt.Fprintf(e.stdout, "(%d documents%s from %s%s)\n",
			len(result.Documents), total, *collection,
			map[bool]string{true: ", truncated at --limit " + strconv.Itoa(effective), false: ""}[result.Truncated])
	}
	return exitOK
}
