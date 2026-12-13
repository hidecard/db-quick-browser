package drivers

import (
	"net/url"
	"strconv"
	"strings"

	"dbquickbrowser/internal/model"
)

// ParseConnectionURL parses a pasted postgres://, mysql:// or
// sqlserver:// connection
// URL into a profile draft plus the password (returned separately so the
// caller can stash it in the keyring / draft-token store). The URL itself
// is never logged or persisted — it may contain a password.
//
// It is a pure function: no I/O, no logging.
func ParseConnectionURL(raw string) (model.Profile, string, error) {
	invalid := func(msg string) (model.Profile, string, error) {
		return model.Profile{}, "", model.NewError("invalid_url", msg, "", false)
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return invalid("Paste a connection URL like postgres://user:pass@host:5432/db")
	}
	u, err := url.Parse(raw)
	if err != nil {
		// Do not include err detail: url.Error embeds the raw URL,
		// password included.
		return invalid("That does not look like a valid connection URL")
	}

	var p model.Profile
	defaultPort := 0
	switch strings.ToLower(u.Scheme) {
	case "postgres", "postgresql":
		p.Driver = "postgres"
		defaultPort = 5432
		p.Schema = "public"
	case "mysql":
		p.Driver = "mysql"
		defaultPort = 3306
	case "sqlserver", "mssql":
		p.Driver = "sqlserver"
		defaultPort = 1433
		p.Schema = "dbo"
	case "oracle":
		p.Driver = "oracle"
		defaultPort = 1521
	default:
		return invalid("Unsupported URL scheme — use postgres://, mysql://, sqlserver:// or oracle://")
	}

	p.Host = u.Hostname()
	if p.Host == "" {
		return invalid("The URL has no host")
	}
	p.Port = defaultPort
	if portText := u.Port(); portText != "" {
		port, err := strconv.Atoi(portText)
		if err != nil || port < 1 || port > 65535 {
			return invalid("The URL port is not valid")
		}
		p.Port = port
	}
	if u.User != nil {
		p.Username = u.User.Username()
	}
	password := ""
	if u.User != nil {
		password, _ = u.User.Password()
	}
	p.Database = strings.TrimPrefix(u.Path, "/")
	if decoded, err := url.PathUnescape(p.Database); err == nil {
		p.Database = decoded
	}

	q := u.Query()
	if p.Driver == "oracle" {
		// oracle://user:pass@host:1521/service, ?sid=ORCL for a
		// SID connection, ?schema=OWNER for the browsed owner.
		if sid := q.Get("sid"); sid != "" {
			p.Database = "sid:" + sid
		}
		if schema := q.Get("schema"); schema != "" {
			p.Schema = schema
		}
		// go-ora spellings: ssl=true + ssl verify=true is TCPS
		// with verification; anything else stays plain (the
		// driver cannot try-then-fallback).
		if strings.EqualFold(q.Get("ssl"), "true") &&
			strings.EqualFold(q.Get("ssl verify"), "true") {
			p.TLSMode = "required"
		}
		if wallet := q.Get("wallet"); wallet != "" {
			p.TLSCAPath = wallet
			p.TLSMode = "required"
		}
	}
	if p.Driver == "sqlserver" {
		if db := q.Get("database"); db != "" {
			p.Database = db
		}
		if schema := q.Get("schema"); schema != "" {
			p.Schema = schema
		}
	}
	// TLS: postgres sslmode / mysql tls parameter spellings.
	tlsValue := firstNonEmpty(q.Get("sslmode"), q.Get("tls"), q.Get("ssl-mode"))
	if p.Driver == "sqlserver" {
		// go-mssqldb spellings: encrypt=disable|true, plus
		// TrustServerCertificate=false means verified TLS.
		switch strings.ToLower(q.Get("encrypt")) {
		case "disable":
			tlsValue = "disable"
		case "true", "mandatory", "yes", "1":
			if strings.EqualFold(q.Get("TrustServerCertificate"), "false") {
				tlsValue = "required"
			} else {
				tlsValue = "preferred"
			}
		case "false", "optional", "no", "0":
			tlsValue = "preferred"
		}
	}
	switch strings.ToLower(tlsValue) {
	case "":
		if p.TLSMode == "" {
			p.TLSMode = "preferred"
		}
	case "disable", "disabled", "false", "skip-verify":
		// skip-verify is MySQL's encrypted-but-unverified mode; the
		// closest profile mode we offer is preferred. Map it there
		// rather than silently disabling TLS.
		if strings.EqualFold(tlsValue, "skip-verify") {
			p.TLSMode = "preferred"
		} else {
			p.TLSMode = "disable"
		}
	case "prefer", "preferred":
		p.TLSMode = "preferred"
	case "require", "required", "true", "verify-ca", "verify-full":
		p.TLSMode = "required"
	default:
		p.TLSMode = "preferred"
	}
	if ca := firstNonEmpty(q.Get("sslrootcert"), q.Get("ssl-ca"), q.Get("tls-ca")); ca != "" {
		p.TLSCAPath = ca
		if p.TLSMode == "preferred" {
			p.TLSMode = "required"
		}
	}
	if p.Driver == "postgres" {
		if schema := firstNonEmpty(q.Get("schema"), firstSearchPath(q.Get("search_path"))); schema != "" {
			p.Schema = schema
		}
	}

	// Environment guess from the hostname: prod is read-only by default.
	hostLower := strings.ToLower(p.Host)
	switch {
	case strings.Contains(hostLower, "prod"):
		p.Color = "prod"
		p.ReadOnly = true
	case strings.Contains(hostLower, "staging") || strings.Contains(hostLower, "stage"):
		p.Color = "staging"
	default:
		p.Color = "local"
	}

	p.ConnectTimeoutSec = 5
	p.QueryTimeoutSec = 30
	p.Name = suggestedName(p)
	return p, password, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// firstSearchPath returns the first schema of a search_path value
// ("app,public" -> "app"), ignoring $user-style entries.
func firstSearchPath(v string) string {
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(strings.Trim(part, `"`))
		if part != "" && !strings.HasPrefix(part, "$") {
			return part
		}
	}
	return ""
}

// suggestedName builds a human profile name from database + host.
func suggestedName(p model.Profile) string {
	name := p.Database
	if name == "" {
		name = p.Driver
	}
	host := p.Host
	if host != "" && host != "127.0.0.1" && host != "localhost" {
		// Keep only the first DNS label so names stay short.
		if i := strings.IndexByte(host, '.'); i > 0 {
			host = host[:i]
		}
		name += " @ " + host
	}
	return name
}
