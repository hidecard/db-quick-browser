// Package querybuilder generates dialect-correct SELECT SQL from
// structured visual-builder state (model.QueryBuilderRequest).
// There is no raw-SQL input anywhere: identifiers are quoted per
// dialect, operators/aggregates/join types are whitelists, and
// values are typed literals (validated numbers/bools, escaped
// text) or bind placeholders in the parameterized form. The
// result is SQL text for the SQL runner — this package never
// executes anything.
package querybuilder

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

var numberPattern = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)

type builder struct {
	dialect drivers.Dialect
	params  []model.QBValue
	// parameterized=false renders escaped literals (runnable SQL);
	// true renders placeholders and collects params.
	parameterized bool
}

// Build validates req and renders both SQL forms.
func Build(req model.QueryBuilderRequest) (model.QueryBuilderResult, error) {
	dialectName := strings.ToLower(strings.TrimSpace(req.Dialect))
	switch dialectName {
	case "sqlite", "mysql", "postgres", "postgresql", "sqlserver", "oracle":
	default:
		return model.QueryBuilderResult{}, model.NewError("invalid_query_builder",
			"Dialect must be sqlite, mysql, postgres, sqlserver or oracle (got "+req.Dialect+")",
			"", false)
	}
	dialect, err := drivers.For(model.Profile{Driver: dialectName})
	if err != nil {
		return model.QueryBuilderResult{}, err
	}
	literal := &builder{dialect: dialect}
	sqlText, err := literal.build(req)
	if err != nil {
		return model.QueryBuilderResult{}, err
	}
	param := &builder{dialect: dialect, parameterized: true}
	paramSQL, err := param.build(req)
	if err != nil {
		return model.QueryBuilderResult{}, err
	}
	params := param.params
	if params == nil {
		params = []model.QBValue{}
	}
	return model.QueryBuilderResult{
		Dialect: dialect.Name(), SQL: sqlText,
		ParameterizedSQL: paramSQL, Params: params,
	}, nil
}

func invalid(format string, args ...any) error {
	return model.NewError("invalid_query_builder", fmt.Sprintf(format, args...), "", false)
}

// ident quotes one identifier. Empty/NUL names are rejected;
// quoting itself escapes embedded quote characters per dialect.
func (b *builder) ident(name, what string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", invalid("%s name is required", what)
	}
	if strings.ContainsRune(name, '\x00') {
		return "", invalid("%s name is invalid", what)
	}
	return b.dialect.QuoteIdent(name), nil
}

// tableRef renders [schema.]table [AS alias].
func (b *builder) tableRef(schema, table, alias string) (string, error) {
	quoted, err := b.ident(table, "Table")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(schema) != "" {
		schemaQuoted, err := b.ident(schema, "Schema")
		if err != nil {
			return "", err
		}
		quoted = schemaQuoted + "." + quoted
	}
	if strings.TrimSpace(alias) != "" {
		aliasQuoted, err := b.ident(alias, "Table alias")
		if err != nil {
			return "", err
		}
		quoted += " AS " + aliasQuoted
	}
	return quoted, nil
}

// columnRef renders [table.]column, with optional aggregate.
// "*" is allowed bare or inside COUNT.
func (b *builder) columnRef(table, column, aggregate string) (string, error) {
	aggregate = strings.ToLower(strings.TrimSpace(aggregate))
	column = strings.TrimSpace(column)
	if column == "*" {
		switch aggregate {
		case "":
			if strings.TrimSpace(table) != "" {
				t, err := b.ident(table, "Table")
				if err != nil {
					return "", err
				}
				return t + ".*", nil
			}
			return "*", nil
		case "count":
			return "COUNT(*)", nil
		default:
			return "", invalid("Aggregate %s cannot be applied to *", aggregate)
		}
	}
	quoted, err := b.ident(column, "Column")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(table) != "" {
		t, err := b.ident(table, "Table")
		if err != nil {
			return "", err
		}
		quoted = t + "." + quoted
	}
	switch aggregate {
	case "":
		return quoted, nil
	case "count", "sum", "avg", "min", "max":
		return strings.ToUpper(aggregate) + "(" + quoted + ")", nil
	case "count-distinct":
		return "COUNT(DISTINCT " + quoted + ")", nil
	default:
		return "", invalid("Unknown aggregate %q (use count, sum, avg, min, max or count-distinct)", aggregate)
	}
}

// literal renders one typed value, or a placeholder in
// parameterized mode (collecting the param).
func (b *builder) literal(v model.QBValue) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(v.Kind))
	if kind == "" {
		kind = "text"
	}
	switch kind {
	case "null":
		return "NULL", nil
	case "number":
		trimmed := strings.TrimSpace(v.Value)
		if !numberPattern.MatchString(trimmed) {
			return "", invalid("Value %q is not a valid number", v.Value)
		}
		if b.parameterized {
			return b.placeholder(model.QBValue{Kind: "number", Value: trimmed}), nil
		}
		return trimmed, nil
	case "bool":
		parsed, err := parseBool(v.Value)
		if err != nil {
			return "", err
		}
		if b.parameterized {
			return b.placeholder(model.QBValue{Kind: "bool", Value: strconv.FormatBool(parsed)}), nil
		}
		if b.dialect.Name() == "postgres" {
			if parsed {
				return "TRUE", nil
			}
			return "FALSE", nil
		}
		if parsed {
			return "1", nil
		}
		return "0", nil
	case "text":
		if b.parameterized {
			return b.placeholder(model.QBValue{Kind: "text", Value: v.Value}), nil
		}
		return b.stringLiteral(v.Value), nil
	default:
		return "", invalid("Unknown value kind %q (use text, number, bool or null)", v.Kind)
	}
}

func (b *builder) placeholder(v model.QBValue) string {
	b.params = append(b.params, v)
	return b.dialect.Placeholder(len(b.params))
}

func parseBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes":
		return true, nil
	case "false", "0", "no":
		return false, nil
	default:
		return false, invalid("Value %q is not a valid boolean", raw)
	}
}

// stringLiteral escapes text per dialect: ” doubling everywhere,
// backslash doubling on MySQL (backslash escapes) and PostgreSQL
// E” form when a backslash is present, N” on SQL Server so
// unicode survives.
func (b *builder) stringLiteral(s string) string {
	switch b.dialect.Name() {
	case "mysql":
		s = strings.ReplaceAll(s, `\`, `\\`)
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	case "postgres":
		if strings.Contains(s, `\`) {
			s = strings.ReplaceAll(s, `\`, `\\`)
			return "E'" + strings.ReplaceAll(s, "'", `\'`) + "'"
		}
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	case "sqlserver":
		return "N'" + strings.ReplaceAll(s, "'", "''") + "'"
	default: // sqlite
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
}

// likePattern escapes a literal for contains/startswith.
func (b *builder) likeEscapeClause() string {
	if b.dialect.Name() == "mysql" {
		return ` ESCAPE '\\'`
	}
	return ` ESCAPE '\'`
}

func escapeLikeLiteral(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// condition renders one WHERE/HAVING predicate.
func (b *builder) condition(c model.QBCondition) (string, error) {
	left, err := b.columnRef(c.Table, c.Column, c.Aggregate)
	if err != nil {
		return "", err
	}
	op := strings.ToLower(strings.TrimSpace(c.Operator))
	switch op {
	case "isnull":
		return left + " IS NULL", nil
	case "notnull":
		return left + " IS NOT NULL", nil
	case "eq", "ne", "gt", "gte", "lt", "lte":
		symbol := map[string]string{
			"eq": "=", "ne": "<>", "gt": ">", "gte": ">=", "lt": "<", "lte": "<=",
		}[op]
		if strings.ToLower(strings.TrimSpace(c.Value.Kind)) == "null" {
			if op == "eq" {
				return left + " IS NULL", nil
			}
			if op == "ne" {
				return left + " IS NOT NULL", nil
			}
			return "", invalid("Operator %s cannot compare against NULL", op)
		}
		value, err := b.literal(c.Value)
		if err != nil {
			return "", err
		}
		return left + " " + symbol + " " + value, nil
	case "like", "ilike":
		if op == "ilike" && b.dialect.Name() != "postgres" {
			return "", invalid("ILIKE is PostgreSQL-only; use LIKE or contains on %s", b.dialect.Name())
		}
		value, err := b.textLiteral(c.Value)
		if err != nil {
			return "", err
		}
		return left + " " + strings.ToUpper(op) + " " + value, nil
	case "contains", "startswith":
		raw := c.Value.Value
		pattern := "%" + escapeLikeLiteral(raw) + "%"
		if op == "startswith" {
			pattern = escapeLikeLiteral(raw) + "%"
		}
		var value string
		if b.parameterized {
			value = b.placeholder(model.QBValue{Kind: "text", Value: pattern})
		} else {
			value = b.stringLiteral(pattern)
		}
		return left + " LIKE " + value + b.likeEscapeClause(), nil
	case "in":
		if len(c.Values) == 0 {
			return "", invalid("IN needs at least one value")
		}
		if len(c.Values) > 1000 {
			return "", invalid("IN supports at most 1000 values")
		}
		parts := make([]string, len(c.Values))
		for i, v := range c.Values {
			lit, err := b.literal(v)
			if err != nil {
				return "", err
			}
			parts[i] = lit
		}
		return left + " IN (" + strings.Join(parts, ", ") + ")", nil
	case "between":
		low, err := b.literal(c.Value)
		if err != nil {
			return "", err
		}
		high, err := b.literal(c.Value2)
		if err != nil {
			return "", err
		}
		return left + " BETWEEN " + low + " AND " + high, nil
	default:
		return "", invalid(
			"Unknown operator %q (use eq, ne, gt, gte, lt, lte, like, ilike, contains, startswith, isnull, notnull, in or between)",
			c.Operator)
	}
}

// textLiteral renders a LIKE pattern value (must be text kind).
func (b *builder) textLiteral(v model.QBValue) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(v.Kind))
	if kind != "" && kind != "text" {
		return "", invalid("LIKE pattern must be a text value")
	}
	if b.parameterized {
		return b.placeholder(model.QBValue{Kind: "text", Value: v.Value}), nil
	}
	return b.stringLiteral(v.Value), nil
}

// conditions joins predicates left-to-right with explicit
// parentheses so AND/OR precedence never surprises:
// ((a) OR (b)) AND (c).
func (b *builder) conditions(list []model.QBCondition) (string, error) {
	var combined string
	for i, c := range list {
		rendered, err := b.condition(c)
		if err != nil {
			return "", err
		}
		if i == 0 {
			combined = "(" + rendered + ")"
			continue
		}
		connector := strings.ToLower(strings.TrimSpace(c.Connector))
		if connector == "" {
			connector = "and"
		}
		if connector != "and" && connector != "or" {
			return "", invalid("Unknown connector %q (use and or or)", c.Connector)
		}
		combined = "(" + combined + " " + strings.ToUpper(connector) +
			" (" + rendered + "))"
	}
	return combined, nil
}

func (b *builder) build(req model.QueryBuilderRequest) (string, error) {
	if req.Limit < 0 || req.Offset < 0 {
		return "", invalid("Limit and offset must not be negative")
	}
	if req.Limit > 100000 {
		return "", invalid("Limit is capped at 100000")
	}
	if req.Offset > 0 && req.Limit == 0 && b.dialect.Name() != "sqlserver" && b.dialect.Name() != "oracle" {
		return "", invalid("Offset needs a limit on %s", b.dialect.Name())
	}
	// Selected columns (empty = *).
	columns := req.Columns
	if len(columns) == 0 {
		columns = []model.QBColumn{{Column: "*"}}
	}
	selectParts := make([]string, len(columns))
	for i, col := range columns {
		rendered, err := b.columnRef(col.Table, col.Column, col.Aggregate)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(col.Alias) != "" {
			alias, err := b.ident(col.Alias, "Column alias")
			if err != nil {
				return "", err
			}
			rendered += " AS " + alias
		}
		selectParts[i] = rendered
	}
	var sb strings.Builder
	sb.WriteString("SELECT ")
	if req.Distinct {
		sb.WriteString("DISTINCT ")
	}
	sb.WriteString(strings.Join(selectParts, ", "))
	from, err := b.tableRef(req.Schema, req.Table, req.TableAlias)
	if err != nil {
		return "", err
	}
	sb.WriteString(" FROM " + from)

	for _, join := range req.Joins {
		rendered, err := b.join(join)
		if err != nil {
			return "", err
		}
		sb.WriteString(" " + rendered)
	}
	if len(req.Where) > 0 {
		where, err := b.conditions(req.Where)
		if err != nil {
			return "", err
		}
		sb.WriteString(" WHERE " + where)
	}
	if len(req.GroupBy) > 0 {
		parts := make([]string, len(req.GroupBy))
		for i, col := range req.GroupBy {
			if strings.TrimSpace(col.Aggregate) != "" {
				return "", invalid("GROUP BY columns cannot have aggregates")
			}
			rendered, err := b.columnRef(col.Table, col.Column, "")
			if err != nil {
				return "", err
			}
			parts[i] = rendered
		}
		sb.WriteString(" GROUP BY " + strings.Join(parts, ", "))
	}
	if len(req.Having) > 0 {
		having, err := b.conditions(req.Having)
		if err != nil {
			return "", err
		}
		sb.WriteString(" HAVING " + having)
	}
	hasOrder := len(req.OrderBy) > 0
	if hasOrder {
		parts := make([]string, len(req.OrderBy))
		for i, order := range req.OrderBy {
			rendered, err := b.columnRef(order.Table, order.Column, order.Aggregate)
			if err != nil {
				return "", err
			}
			if order.Desc {
				rendered += " DESC"
			} else {
				rendered += " ASC"
			}
			parts[i] = rendered
		}
		sb.WriteString(" ORDER BY " + strings.Join(parts, ", "))
	}
	// Limit/offset: validated ints rendered literally in both forms.
	if b.dialect.Name() == "sqlserver" || b.dialect.Name() == "oracle" {
		if req.Limit > 0 || req.Offset > 0 {
			if !hasOrder {
				if b.dialect.Name() == "oracle" {
					sb.WriteString(" ORDER BY 1")
				} else {
					sb.WriteString(" ORDER BY (SELECT NULL)")
				}
			}
			limit := req.Limit
			if limit == 0 {
				// OFFSET without FETCH is valid T-SQL.
				sb.WriteString(fmt.Sprintf(" OFFSET %d ROWS", req.Offset))
			} else {
				sb.WriteString(fmt.Sprintf(
					" OFFSET %d ROWS FETCH NEXT %d ROWS ONLY", req.Offset, limit))
			}
		}
	} else if req.Limit > 0 {
		sb.WriteString(fmt.Sprintf(" LIMIT %d", req.Limit))
		if req.Offset > 0 {
			sb.WriteString(fmt.Sprintf(" OFFSET %d", req.Offset))
		}
	}
	return sb.String(), nil
}

func (b *builder) join(join model.QBJoin) (string, error) {
	joinType := strings.ToLower(strings.TrimSpace(join.Type))
	if joinType == "" {
		joinType = "inner"
	}
	keyword := map[string]string{
		"inner": "INNER JOIN", "left": "LEFT JOIN",
		"right": "RIGHT JOIN", "full": "FULL OUTER JOIN",
		"cross": "CROSS JOIN",
	}[joinType]
	if keyword == "" {
		return "", invalid("Unknown join type %q (use inner, left, right, full or cross)", join.Type)
	}
	table, err := b.tableRef(join.Schema, join.Table, join.Alias)
	if err != nil {
		return "", err
	}
	if joinType == "cross" {
		return keyword + " " + table, nil
	}
	left, err := b.columnRef(join.LeftTable, join.LeftColumn, "")
	if err != nil {
		return "", err
	}
	right, err := b.columnRef(join.RightTable, join.RightColumn, "")
	if err != nil {
		return "", err
	}
	operator := strings.TrimSpace(join.Operator)
	if operator == "" {
		operator = "="
	}
	switch operator {
	case "=", "<>", "!=", "<", "<=", ">", ">=":
	default:
		return "", invalid("Unknown join operator %q", join.Operator)
	}
	if operator == "!=" {
		operator = "<>"
	}
	return keyword + " " + table + " ON " + left + " " + operator + " " + right, nil
}
