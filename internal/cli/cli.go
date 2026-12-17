// Package cli implements dbes (deprecated alias: dbqb), the
// command-line companion to the Database Engineering Studio desktop
// app (formerly DB Quick-Browser). It is pure Go (no Wails import) and
// reuses the desktop backend packages — storage (app.db profiles),
// secrets (OS keyring / encrypted fallback), drivers, connect (SSH
// tunnels), query, schema, export, phase9 and power — so safety
// behaviour (read-only guard, destructive-statement confirmation,
// password handling) matches the desktop app exactly.
//
// Exit codes: 0 success, 1 runtime/query failure, 2 usage error,
// 3 safety-guard refusal (read-only mutation, destructive statement
// without --yes, SQL command against a Redis/MongoDB profile).
package cli

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/connect"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/schema"
	"dbquickbrowser/internal/secrets"
	"dbquickbrowser/internal/sshtunnel"
	"dbquickbrowser/internal/storage"
	"dbquickbrowser/internal/version"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
	exitGuard = 3
)

// cliError carries an exit code with its message.
type cliError struct {
	code int
	msg  string
}

func (e *cliError) Error() string { return e.msg }

func usageErr(format string, args ...any) error {
	return &cliError{code: exitUsage, msg: fmt.Sprintf(format, args...)}
}

func guardErr(format string, args ...any) error {
	return &cliError{code: exitGuard, msg: fmt.Sprintf(format, args...)}
}

var errHelp = errors.New("help requested")

type env struct {
	prog    string // invoked name: "dbes" (primary) or "dbqb" (alias)
	stdout  io.Writer
	stderr  io.Writer
	dataDir string // --data-dir override, "" = DBQB_DATA_DIR / OS config dir

	store   *storage.Store
	secrets *secrets.Store
	scrub   []string // secret values to redact from any output
}

// Run executes one dbes invocation and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	return RunAs("dbes", args, stdout, stderr)
}

// RunAs is Run with an explicit program name for usage/version output.
// The dbqb binary passes "dbqb" so the deprecated alias stays honest in
// its own help text; anything else is normalised to "dbes".
func RunAs(prog string, args []string, stdout, stderr io.Writer) int {
	if prog != "dbqb" {
		prog = "dbes"
	}
	e := &env{prog: prog, stdout: stdout, stderr: stderr}
	defer e.closeStore()

	// Global flags before the subcommand: --data-dir, --help, --version.
	for len(args) > 0 {
		a := args[0]
		switch {
		case a == "--data-dir":
			if len(args) < 2 {
				return e.fail(usageErr("--data-dir needs a directory argument"))
			}
			e.dataDir = args[1]
			args = args[2:]
		case strings.HasPrefix(a, "--data-dir="):
			e.dataDir = strings.TrimPrefix(a, "--data-dir=")
			args = args[1:]
		case a == "help" || a == "--help" || a == "-h":
			if len(args) > 1 {
				return e.commandHelp(args[1])
			}
			fmt.Fprint(stdout, e.help())
			return exitOK
		case a == "version" || a == "--version" || a == "-v":
			fmt.Fprintf(stdout, "%s %s\n", e.prog, version.Current)
			return exitOK
		default:
			goto dispatch
		}
	}
dispatch:
	if len(args) == 0 {
		fmt.Fprint(stderr, e.help())
		return exitUsage
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "profiles":
		return e.cmdProfiles(rest)
	case "query":
		return e.cmdQuery(rest)
	case "export":
		return e.cmdExport(rest)
	case "schema-doc":
		return e.cmdSchemaDoc(rest)
	case "diff":
		return e.cmdDiff(rest)
	case "search":
		return e.cmdSearch(rest)
	case "quality":
		return e.cmdQuality(rest)
	case "ping":
		return e.cmdPing(rest)
	case "redis":
		return e.cmdRedis(rest)
	case "mongo":
		return e.cmdMongo(rest)
	case "connection":
		return e.cmdConnection(rest)
	case "schema":
		return e.cmdSchema(rest)
	case "migration":
		return e.cmdMigration(rest)
	case "data":
		return e.cmdData(rest)
	case "backup":
		return e.cmdBackup(rest)
	case "test":
		return e.cmdTest(rest)
	case "audit":
		return e.cmdAudit(rest)
	default:
		fmt.Fprintf(stderr, "error: unknown command %q\n\n", cmd)
		fmt.Fprint(stderr, e.help())
		return exitUsage
	}
}

// usage returns one command's help with the invoked program name.
func (e *env) usage(cmd string) string {
	return strings.ReplaceAll(commandHelpText[cmd], "dbqb", e.prog)
}

// help returns the top-level help with the invoked program name.
func (e *env) help() string {
	return strings.ReplaceAll(helpText, "dbqb", e.prog)
}

func (e *env) commandHelp(cmd string) int {
	text, ok := commandHelpText[cmd]
	text = strings.ReplaceAll(text, "dbqb", e.prog)
	if !ok {
		fmt.Fprintf(e.stderr, "error: unknown command %q\n\n", cmd)
		fmt.Fprint(e.stderr, e.help())
		return exitUsage
	}
	fmt.Fprint(e.stdout, text)
	return exitOK
}

// fail prints err to stderr (secrets scrubbed) and returns its exit code.
func (e *env) fail(err error) int {
	if errors.Is(err, errHelp) {
		return exitOK
	}
	code := exitError
	var ce *cliError
	if errors.As(err, &ce) {
		code = ce.code
	}
	fmt.Fprintf(e.stderr, "error: %s\n", e.scrubText(errText(err)))
	return code
}

// errText renders an error for the terminal. AppErrors show their
// human message plus detail; anything else shows as-is.
func errText(err error) string {
	var ae *model.AppError
	if errors.As(err, &ae) {
		if ae.Detail != "" && ae.Detail != ae.Message {
			return ae.Message + " (" + ae.Detail + ")"
		}
		return ae.Message
	}
	return err.Error()
}

func (e *env) scrubText(s string) string {
	for _, secret := range e.scrub {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "***")
		}
	}
	return s
}

// --- app.db / secrets (same locations as the desktop app) ---

// openStore opens app.db exactly where the desktop app does:
// --data-dir if given, else DBQB_DATA_DIR, else
// <OS config dir>/db-quick-browser/app.db (storage.DefaultPath).
// The secrets store uses the same directory for its encrypted
// fallback, and the OS keyring otherwise — identical to the app.
func (e *env) openStore() error {
	if e.store != nil {
		return nil
	}
	var path string
	if e.dataDir != "" {
		path = filepath.Join(e.dataDir, "app.db")
	} else {
		p, err := storage.DefaultPath()
		if err != nil {
			return fmt.Errorf("could not resolve the app data directory: %w", err)
		}
		path = p
	}
	store, err := storage.Open(path)
	if err != nil {
		return fmt.Errorf("could not open app storage at %s: %w", path, err)
	}
	e.store = store
	e.secrets = secrets.New(filepath.Dir(path))
	return nil
}

func (e *env) closeStore() {
	if e.store != nil {
		e.store.Close()
		e.store = nil
	}
}

// secretFor returns the stored password for a profile ("" if none),
// mirroring the desktop app. The value is registered for scrubbing
// and never printed.
func (e *env) secretFor(ref string) string {
	if e.secrets == nil || ref == "" {
		return ""
	}
	pw, err := e.secrets.Get(ref)
	if err != nil {
		return ""
	}
	if pw != "" {
		e.scrub = append(e.scrub, pw)
	}
	return pw
}

// resolveProfile finds a profile by numeric id, exact name, or
// case-insensitive name. Ambiguous names are an error.
func (e *env) resolveProfile(ref string) (model.Profile, error) {
	if err := e.openStore(); err != nil {
		return model.Profile{}, err
	}
	profiles, err := e.store.ListProfiles()
	if err != nil {
		return model.Profile{}, err
	}
	if id, err := strconv.ParseInt(strings.TrimSpace(ref), 10, 64); err == nil {
		for _, p := range profiles {
			if p.ID == id {
				return p, nil
			}
		}
	}
	var exact, folded []model.Profile
	for _, p := range profiles {
		if p.Name == ref {
			exact = append(exact, p)
		} else if strings.EqualFold(p.Name, ref) {
			folded = append(folded, p)
		}
	}
	matches := exact
	if len(matches) == 0 {
		matches = folded
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return model.Profile{}, fmt.Errorf(
			"profile %q not found — run `%s profiles list` to see saved profiles", ref, e.prog)
	default:
		ids := make([]string, len(matches))
		for i, p := range matches {
			ids[i] = strconv.FormatInt(p.ID, 10)
		}
		return model.Profile{}, fmt.Errorf(
			"profile name %q is ambiguous (ids %s) — use the numeric id",
			ref, strings.Join(ids, ", "))
	}
}

// settings returns persisted settings, or defaults (never blocks).
func (e *env) settings() model.Settings {
	if err := e.openStore(); err == nil {
		if s, err := e.store.GetSettings(); err == nil {
			return s
		}
	}
	return model.DefaultSettings()
}

// queryTimeout is min(profile, settings) over positive values,
// defaulting to 30s — same rule as the desktop app.
func (e *env) queryTimeout(p model.Profile) time.Duration {
	timeout := time.Duration(0)
	for _, sec := range []int{p.QueryTimeoutSec, e.settings().QueryTimeoutSec} {
		if sec <= 0 {
			continue
		}
		d := time.Duration(sec) * time.Second
		if timeout == 0 || d < timeout {
			timeout = d
		}
	}
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	return timeout
}

func connectTimeout(p model.Profile) time.Duration {
	if p.ConnectTimeoutSec > 0 {
		return time.Duration(p.ConnectTimeoutSec) * time.Second
	}
	return 5 * time.Second
}

// conn is one live SQL connection plus its schema service.
type conn struct {
	profile model.Profile
	db      *sql.DB
	dialect drivers.Dialect
	schema  *schema.Service
	tunnel  *sshtunnel.Tunnel
}

func (c *conn) close() {
	c.db.Close()
	if c.tunnel != nil {
		c.tunnel.Close()
	}
}

// connectSQL opens a SQL profile exactly like the desktop app's
// ConnectProfile: stored password from the secrets store, SSH
// tunnel when enabled, ping, then session read-only (layer 3).
func (e *env) connectSQL(p model.Profile) (*conn, error) {
	if drivers.IsNoSQL(p.Driver) {
		return nil, guardErr(
			"profile %q is a %s profile — SQL commands are not supported for Redis/MongoDB; "+
				"use `%s redis` / `%s mongo` (read-only) or `%s ping --profile %s`", e.prog, e.prog, e.prog,
			p.Name, strings.ToLower(p.Driver), p.Name)
	}
	dialect, err := drivers.For(p)
	if err != nil {
		return nil, err
	}
	db, tunnel, err := connect.Open(p, dialect,
		e.secretFor(p.SecretRef), e.secretFor(p.SSHSecretRef),
		e.secretFor(p.SSHKeyPassphraseRef))
	if err != nil {
		return nil, err
	}
	c := &conn{profile: p, db: db, dialect: dialect, tunnel: tunnel}
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout(p))
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		c.close()
		return nil, err
	}
	if p.ReadOnly {
		if err := dialect.ApplyReadOnly(ctx, db); err != nil {
			c.close()
			return nil, err
		}
	}
	c.schema = schema.New(dialect, db)
	_ = e.store.TouchProfile(p.ID)
	return c, nil
}

// --- flag parsing (interspersed: flags may follow positionals) ---

type cmdFlags struct {
	fs      *flag.FlagSet
	help    *bool
	helpAlt *bool
}

func (e *env) newFlags(name string) *cmdFlags {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	cf := &cmdFlags{fs: fs}
	fs.StringVar(&e.dataDir, "data-dir", e.dataDir,
		"app data directory holding app.db (default: DBQB_DATA_DIR or OS config dir)")
	cf.help = fs.Bool("help", false, "show help for this command")
	cf.helpAlt = fs.Bool("h", false, "show help for this command")
	return cf
}

// parse parses args allowing flags anywhere; "--" ends flag parsing.
// Returns positional arguments. errHelp means --help was given and
// the command usage has already been printed to stdout.
func (e *env) parse(cf *cmdFlags, usage string, args []string) ([]string, error) {
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if len(a) > 1 && a[0] == '-' && a != "-" {
			name := strings.TrimLeft(a, "-")
			value, hasValue := "", false
			if j := strings.Index(name, "="); j >= 0 {
				value, name, hasValue = name[j+1:], name[:j], true
			}
			f := cf.fs.Lookup(name)
			if f == nil {
				return nil, usageErr("unknown flag --%s\n%s", name, usage)
			}
			if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
				if !hasValue {
					value = "true"
				}
			} else if !hasValue {
				if i+1 >= len(args) {
					return nil, usageErr("flag --%s needs a value\n%s", name, usage)
				}
				i++
				value = args[i]
			}
			if err := cf.fs.Set(name, value); err != nil {
				return nil, usageErr("invalid value for --%s: %s\n%s", name, err, usage)
			}
			continue
		}
		pos = append(pos, a)
	}
	if *cf.help || *cf.helpAlt {
		fmt.Fprint(e.stdout, usage)
		return nil, errHelp
	}
	return pos, nil
}

// requireProfileFlag validates a --profile value was given.
func requireProfileFlag(value, usage string) error {
	if strings.TrimSpace(value) == "" {
		return usageErr("--profile <id|name> is required\n%s", usage)
	}
	return nil
}

// writeOut writes content to out ("" or "-" = stdout). When writing
// to stdout the summary goes to stderr so piped output stays clean;
// otherwise the summary goes to stdout.
func (e *env) writeOut(out, content, summary string) error {
	if out == "" || out == "-" {
		if _, err := io.WriteString(e.stdout, content); err != nil {
			return err
		}
		if summary != "" {
			fmt.Fprintln(e.stderr, summary)
		}
		return nil
	}
	if err := os.WriteFile(out, []byte(content), 0o600); err != nil {
		return err
	}
	if summary != "" {
		fmt.Fprintln(e.stdout, summary)
	}
	return nil
}
