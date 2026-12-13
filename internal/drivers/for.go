package drivers

import (
	"strings"

	"dbquickbrowser/internal/model"
)

// IsNoSQL reports whether a driver uses the Redis/MongoDB browsers
// instead of a SQL session.
func IsNoSQL(driver string) bool {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "redis", "mongodb":
		return true
	}
	return false
}

// For returns the SQL dialect for a profile. It is the single
// profile->dialect mapping shared by the desktop app and the dbqb
// CLI. Redis/MongoDB profiles have no SQL dialect and get a
// "nosql_profile" error; unknown drivers get "unsupported_driver".
func For(p model.Profile) (Dialect, error) {
	switch strings.ToLower(strings.TrimSpace(p.Driver)) {
	case "", "sqlite":
		return SQLite{}, nil
	case "mysql":
		return MySQL{}, nil
	case "postgres", "postgresql":
		schemaName := p.Schema
		if schemaName == "" {
			schemaName = "public"
		}
		return Postgres{Schema: schemaName}, nil
	case "oracle":
		return Oracle{Schema: p.Schema, Username: p.Username}, nil
	case "sqlserver":
		schemaName := p.Schema
		if schemaName == "" {
			schemaName = "dbo"
		}
		return SQLServer{Schema: schemaName}, nil
	case "redis", "mongodb":
		return nil, model.NewError("nosql_profile",
			"This is a "+strings.ToLower(strings.TrimSpace(p.Driver))+
				" profile — it has no SQL session. Open it in the Explore tab instead", "", false)
	default:
		return nil, model.NewError("unsupported_driver",
			"Unsupported driver: "+p.Driver, "", false)
	}
}
