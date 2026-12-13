package fakedata

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/model"
)

// Generator names (the FakeColumnPlan.Generator contract).
const (
	GenName     = "name"
	GenEmail    = "email"
	GenPhone    = "phone"
	GenCity     = "city"
	GenCompany  = "company"
	GenLorem    = "lorem"
	GenText     = "text"
	GenInt      = "int"
	GenFloat    = "float"
	GenDecimal  = "decimal"
	GenMoney    = "money"
	GenDate     = "date"
	GenDatetime = "datetime"
	GenBool     = "bool"
	GenUUID     = "uuid"
	GenEnum     = "enum"
	GenFK       = "fk"
	GenSkip     = "skip"
)

var knownGenerators = map[string]bool{
	GenName: true, GenEmail: true, GenPhone: true, GenCity: true,
	GenCompany: true, GenLorem: true, GenText: true, GenInt: true,
	GenFloat: true, GenDecimal: true, GenMoney: true, GenDate: true,
	GenDatetime: true, GenBool: true, GenUUID: true, GenEnum: true,
	GenFK: true, GenSkip: true,
}

// InferGenerator picks a generator from a column's name and declared
// type. Primary-key / auto-increment columns are skipped (the
// database generates them); the caller rewrites foreign-key columns
// to GenFK. An explicit plan from the frontend always wins over this
// inference (except FK sampling — see resolvePlans).
func InferGenerator(col model.ColumnInfo) string {
	typ := strings.ToLower(strings.TrimSpace(col.Type))
	name := strings.ToLower(col.Name)
	if col.PK || strings.Contains(typ, "auto_increment") ||
		strings.Contains(strings.ToLower(col.DefaultValue), "nextval(") ||
		strings.HasPrefix(typ, "serial") || strings.HasPrefix(typ, "bigserial") ||
		strings.HasPrefix(typ, "smallserial") {
		return GenSkip
	}
	if values := parseMySQLEnum(typ); len(values) > 0 {
		return GenEnum
	}
	// Type-driven generators first: a boolean named "is_active" or a
	// uuid named "token" must not fall through to name heuristics.
	switch {
	case strings.Contains(typ, "bool") || typ == "tinyint(1)" ||
		typ == "tinyint(1) unsigned":
		return GenBool
	case strings.Contains(typ, "uuid"):
		return GenUUID
	case strings.Contains(typ, "datetime") || strings.Contains(typ, "timestamp"):
		return GenDatetime
	case typ == "date" || strings.HasPrefix(typ, "date("):
		return GenDate
	case strings.Contains(typ, "decimal") || strings.Contains(typ, "numeric"):
		if isMoneyName(name) {
			return GenMoney
		}
		return GenDecimal
	case strings.Contains(typ, "double") || strings.Contains(typ, "float") ||
		typ == "real" || strings.HasPrefix(typ, "real("):
		if isMoneyName(name) {
			return GenMoney
		}
		return GenFloat
	case isIntType(typ):
		// Integer money columns (price in kyat) stay integers.
		return GenInt
	case strings.Contains(typ, "json"):
		return GenText
	case strings.Contains(typ, "blob") || strings.Contains(typ, "bytea") ||
		strings.Contains(typ, "binary"):
		return GenSkip
	}
	// Text-ish (or untyped SQLite) columns: infer from the name.
	switch {
	case name == "email" || strings.HasSuffix(name, "_email") ||
		strings.Contains(name, "e_mail"):
		return GenEmail
	case containsAny(name, "phone", "mobile", "tel"):
		return GenPhone
	case name == "city" || strings.HasSuffix(name, "_city") ||
		name == "town" || strings.HasSuffix(name, "_town"):
		return GenCity
	case containsAny(name, "company", "business", "shop_name", "store_name",
		"organization", "organisation"):
		return GenCompany
	case name == "name" || strings.HasSuffix(name, "_name") ||
		containsAny(name, "first_name", "last_name", "full_name",
			"customer", "username", "user_name", "author", "owner"):
		return GenName
	case containsAny(name, "uuid", "guid"):
		return GenUUID
	case strings.HasSuffix(name, "_at") || containsAny(name, "created", "updated"):
		return GenDatetime
	case strings.Contains(name, "date") || strings.HasSuffix(name, "_on"):
		return GenDate
	case isMoneyName(name):
		return GenMoney
	case containsAny(name, "description", "body", "content", "bio",
		"about", "note", "remark", "comment", "address", "summary"):
		return GenLorem
	case strings.Contains(typ, "text") || strings.Contains(typ, "clob"):
		return GenLorem
	default:
		return GenText
	}
}

func isMoneyName(name string) bool {
	return containsAny(name, "price", "amount", "total", "cost",
		"salary", "balance", "fee", "payment", "revenue", "budget")
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func isIntType(typ string) bool {
	base := typ
	if i := strings.IndexAny(base, "( "); i >= 0 {
		base = base[:i]
	}
	switch base {
	case "int", "integer", "bigint", "smallint", "mediumint", "tinyint",
		"int2", "int4", "int8", "year", "bit":
		return true
	}
	return false
}

var mysqlEnumRe = regexp.MustCompile(`^enum\((.*)\)$`)

// parseMySQLEnum extracts the values from a MySQL enum('a','b') type.
// Returns nil for non-enum types.
func parseMySQLEnum(typ string) []string {
	m := mysqlEnumRe.FindStringSubmatch(strings.TrimSpace(typ))
	if m == nil {
		return nil
	}
	var values []string
	rest := m[1]
	for len(rest) > 0 {
		rest = strings.TrimSpace(rest)
		if !strings.HasPrefix(rest, "'") {
			return nil
		}
		rest = rest[1:]
		var b strings.Builder
		closed := false
		for len(rest) > 0 {
			c := rest[0]
			if c == '\'' {
				if len(rest) > 1 && rest[1] == '\'' {
					b.WriteByte('\'')
					rest = rest[2:]
					continue
				}
				rest = rest[1:]
				closed = true
				break
			}
			if c == '\\' && len(rest) > 1 {
				b.WriteByte(rest[1])
				rest = rest[2:]
				continue
			}
			b.WriteByte(c)
			rest = rest[1:]
		}
		if !closed {
			return nil
		}
		values = append(values, b.String())
		rest = strings.TrimSpace(strings.TrimPrefix(rest, ","))
	}
	return values
}

var varcharLenRe = regexp.MustCompile(`\((\d+)\)`)

// columnLength returns the declared length of varchar(n)/char(n), or
// 0 when unbounded/unknown.
func columnLength(typ string) int {
	t := strings.ToLower(typ)
	if !strings.Contains(t, "char") {
		return 0
	}
	m := varcharLenRe.FindStringSubmatch(t)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// --- Value generation ---

// Myanmar names and cities: the app's users are mostly in Myanmar, so
// generated people/places should look local. Names combine a given
// name with an optional second element.
var myanmarGivenNames = []string{
	"Aung", "Aye", "Bo", "Chit", "Ei", "Hla", "Hnin", "Htay", "Kaung",
	"Khine", "Ko", "Kyaw", "Khin", "Lin", "Ma", "May", "Moe", "Myat",
	"Nanda", "Nay", "Nilar", "Nu", "Phyo", "Sanda", "Sandar", "Sein",
	"Shwe", "Soe", "Su", "Than", "Thant", "Thaw", "Thein", "Thin",
	"Thiri", "Thu", "Thura", "Tin", "Tun", "Win", "Wai", "Yan",
	"Ye", "Yin", "Zaw", "Zin", "Aye Chan", "Ei Ei", "Htet", "Khaing",
	"Lae", "Mya", "Nwe", "Pyae", "Sai", "Thazin", "Wint", "Yadanar",
}

var myanmarNameParts = []string{
	"Aung", "Chan", "Htay", "Htet", "Kaung", "Khant", "Kyaw", "Lin",
	"Min", "Moe", "Myat", "Naing", "Oo", "Phyo", "Sithu", "Soe",
	"Than", "Thant", "Thein", "Thu", "Thura", "Tun", "Win", "Yan",
	"Ye", "Zaw", "Zin", "Hlaing", "Khaing", "Maung", "Nyein", "Paing",
}

var myanmarCities = []string{
	"Yangon", "Mandalay", "Naypyidaw", "Bago", "Mawlamyine", "Pathein",
	"Monywa", "Meiktila", "Taunggyi", "Sittwe", "Hpa-An", "Pyay",
	"Myitkyina", "Lashio", "Myeik", "Dawei", "Magway", "Sagaing",
	"Pyin Oo Lwin", "Kalay", "Pakokku", "Shwebo", "Hinthada", "Loikaw",
	"Hakha", "Bhamo", "Taungoo", "Thanlyin", "Dala", "Kyauktada",
}

var companyWords = []string{
	"Shwe", "Aung", "Golden", "Mandalay", "Yangon", "Ayeyarwady",
	"Thiri", "Mya", "Royal", "Star", "Diamond", "Lotus", "River",
	"Summit", "Bright", "Union", "Pioneer", "Harmony", "Emerald",
	"Pearl", "Sky", "Ocean", "Mountain", "Garden", "Bridge",
}

var companyKinds = []string{
	"Trading", "Technologies", "Solutions", "Logistics", "Foods",
	"Textiles", "Electronics", "Construction", "Travels", "Media",
	"Pharma", "Agro", "Services", "Mart", "Express",
}

var loremWords = []string{
	"lorem", "ipsum", "dolor", "sit", "amet", "consectetur",
	"adipiscing", "elit", "sed", "do", "eiusmod", "tempor",
	"incididunt", "ut", "labore", "et", "dolore", "magna", "aliqua",
	"enim", "ad", "minim", "veniam", "quis", "nostrud", "exercitation",
	"ullamco", "laboris", "nisi", "aliquip", "ex", "ea", "commodo",
	"consequat", "duis", "aute", "irure", "in", "reprehenderit",
	"voluptate", "velit", "esse", "cillum", "fugiat", "nulla",
	"pariatur", "excepteur", "sint", "occaecat", "cupidatat", "non",
	"proident", "sunt", "culpa", "qui", "officia", "deserunt",
	"mollit", "anim", "id", "est", "laborum",
}

var textWords = []string{
	"alpha", "bravo", "cedar", "delta", "ember", "flora", "garnet",
	"harbor", "ivory", "jade", "karma", "lotus", "maple", "nova",
	"onyx", "pearl", "quartz", "river", "solar", "tulip", "urban",
	"velvet", "willow", "xenon", "yonder", "zephyr", "amber", "birch",
	"coral", "dune", "elm", "fern", "grove", "hazel", "iris", "juniper",
}

// generator produces display-string values for one column. seq is the
// 0-based row index, used to guarantee uniqueness where required.
type generator struct {
	rng    *rand.Rand
	col    model.ColumnInfo
	plan   model.FakeColumnPlan
	unique bool
	locale *LocaleData // nil = built-in Myanmar
}

func (g *generator) pick(list []string) string {
	return list[g.rng.IntN(len(list))]
}

func (g *generator) personName() string {
	if g.locale != nil && g.locale.NamePattern != "" {
		return g.renderPattern(g.locale.NamePattern, -1)
	}
	if g.locale != nil {
		return g.givenName() + " " + g.familyName()
	}
	name := g.pick(myanmarGivenNames)
	if g.rng.IntN(3) != 0 {
		name += " " + g.pick(myanmarNameParts)
	}
	return name
}

// value returns the display string for row seq. Enum/FK sampling is
// handled by the caller (it needs database values); every other
// generator is pure RNG, which is what makes a seed reproducible.
func (g *generator) value(seq int) string {
	var v string
	switch g.plan.Generator {
	case GenName:
		v = g.personName()
		if g.unique {
			v += " " + strconv.Itoa(seq+1)
		}
	case GenEmail:
		first := asciiLocalPart(strings.Fields(g.givenName())[0])
		last := asciiLocalPart(g.familyName())
		if first == "" {
			first = asciiLocalPart(g.pick(g.words()))
		}
		if first == "" {
			first = "user"
		}
		local := first
		if last != "" {
			local += "." + last
		}
		if g.unique {
			local += strconv.Itoa(seq + 1)
		} else {
			local += strconv.Itoa(g.rng.IntN(1000))
		}
		v = local + "@example.com"
	case GenPhone:
		if g.locale != nil && g.locale.PhonePattern != "" {
			if g.unique {
				v = g.renderPattern(g.locale.PhonePattern, seq)
			} else {
				v = g.renderPattern(g.locale.PhonePattern, -1)
			}
		} else if g.unique {
			// Myanmar mobile: 09 + 9 digits.
			v = fmt.Sprintf("09%09d", 100000000+seq)
		} else {
			v = fmt.Sprintf("09%08d", g.rng.IntN(100000000))
		}
	case GenCity:
		v = g.cityName()
		if g.unique {
			v += " " + strconv.Itoa(seq+1)
		}
	case GenCompany:
		v = g.companyName()
		if g.unique {
			v += " " + strconv.Itoa(seq+1)
		}
	case GenLorem:
		if g.locale != nil && g.locale.AddressPattern != "" &&
			strings.Contains(strings.ToLower(g.col.Name), "address") {
			if g.unique {
				v = g.renderPattern(g.locale.AddressPattern, seq)
			} else {
				v = g.renderPattern(g.locale.AddressPattern, -1)
			}
		} else {
			v = g.lorem()
		}
	case GenText:
		if strings.Contains(strings.ToLower(g.col.Type), "json") {
			v = fmt.Sprintf(`{"key":%q,"value":%d}`,
				g.pick(g.words()), g.rng.IntN(10000))
			break
		}
		v = g.pick(g.words()) + "-" + g.pick(g.words())
		if g.unique {
			v += "-" + strconv.Itoa(seq+1)
		} else {
			v += "-" + strconv.Itoa(g.rng.IntN(10000))
		}
	case GenInt:
		v = strconv.FormatInt(g.intValue(), 10)
	case GenFloat:
		v = strconv.FormatFloat(g.rng.Float64()*1000, 'f', 2, 64)
	case GenDecimal:
		v = strconv.FormatFloat(g.rng.Float64()*10000, 'f', 2, 64)
	case GenMoney:
		// Whole kyat amounts, 1,000–500,000, two decimals for
		// decimal-typed columns.
		amount := float64(1000 + g.rng.IntN(499000))
		v = strconv.FormatFloat(amount, 'f', 2, 64)
	case GenDate:
		v = g.randomDate().Format("2006-01-02")
	case GenDatetime:
		v = g.randomDate().Format("2006-01-02 15:04:05")
	case GenBool:
		if g.rng.IntN(2) == 0 {
			v = "true"
		} else {
			v = "false"
		}
	case GenUUID:
		v = g.uuid(seq)
	case GenEnum:
		if len(g.plan.EnumValues) > 0 {
			v = g.plan.EnumValues[g.rng.IntN(len(g.plan.EnumValues))]
		}
	default:
		v = ""
	}
	return truncateToColumn(v, g.col, g.unique, seq)
}

// intValue ranges by column-name hints, capped for small types.
func (g *generator) intValue() int64 {
	name := strings.ToLower(g.col.Name)
	typ := strings.ToLower(g.col.Type)
	var lo, hi int64 = 1, 10000
	switch {
	case strings.Contains(name, "age"):
		lo, hi = 18, 70
	case strings.Contains(name, "year"):
		lo, hi = 2000, 2026
	case containsAny(name, "quantity", "qty", "stock", "count"):
		lo, hi = 1, 500
	case containsAny(name, "rating", "stars"):
		lo, hi = 1, 5
	case containsAny(name, "percent", "percentage"):
		lo, hi = 0, 100
	case isMoneyName(name):
		lo, hi = 1000, 500000
	}
	if strings.HasPrefix(typ, "tinyint") && hi > 127 {
		hi = 127
	}
	if strings.HasPrefix(typ, "smallint") && hi > 32767 {
		hi = 32767
	}
	if hi <= lo {
		return lo
	}
	return lo + g.rng.Int64N(hi-lo+1)
}

// randomDate is a random moment in the last ~5 years (fixed window
// ending 2026-01-01 so a seed stays reproducible over time).
func (g *generator) randomDate() time.Time {
	start := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	span := int64(5 * 365 * 24 * time.Hour / time.Second)
	return start.Add(time.Duration(g.rng.Int64N(span)) * time.Second)
}

func (g *generator) lorem() string {
	typ := strings.ToLower(g.col.Type)
	sentences := 1 + g.rng.IntN(2)
	if strings.Contains(typ, "text") || strings.Contains(typ, "clob") {
		sentences = 2 + g.rng.IntN(3)
	}
	parts := make([]string, sentences)
	for i := range parts {
		words := 5 + g.rng.IntN(8)
		ws := make([]string, words)
		for j := range ws {
			if g.locale != nil && len(g.locale.Words) > 0 {
				ws[j] = g.pick(g.locale.Words)
			} else {
				ws[j] = g.pick(loremWords)
			}
		}
		sentence := strings.Join(ws, " ")
		if sentence != "" && sentence[0] < 0x80 {
			sentence = strings.ToUpper(sentence[:1]) + sentence[1:]
		}
		parts[i] = sentence + "."
	}
	return strings.Join(parts, " ")
}

// uuid builds an RFC 4122 version-4 UUID from the seeded RNG. For a
// unique column the sequence is mixed into the last bytes so values
// are guaranteed distinct while keeping UUID format.
func (g *generator) uuid(seq int) string {
	var b [16]byte
	for i := range b {
		b[i] = byte(g.rng.IntN(256) & 0xff)
	}
	if g.unique {
		b[12] ^= byte((seq >> 24) & 0xff)
		b[13] ^= byte((seq >> 16) & 0xff)
		b[14] ^= byte((seq >> 8) & 0xff)
		b[15] ^= byte(seq & 0xff)
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant
	return fmt.Sprintf("%x-%x-%x-%x-%x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// truncateToColumn fits a value into varchar(n). For unique columns
// the sequence suffix (already appended by the generator) is kept:
// the base is truncated so base+suffix fits.
func truncateToColumn(v string, col model.ColumnInfo, unique bool, seq int) string {
	limit := columnLength(col.Type)
	if limit <= 0 || len([]rune(v)) <= limit {
		return v
	}
	// Rune-safe: locale names may be multibyte (varchar(n) counts
	// characters on PostgreSQL/MySQL).
	runes := []rune(v)
	if unique {
		suffix := strconv.Itoa(seq + 1)
		if strings.HasSuffix(v, suffix) && len(suffix) < limit {
			return string(runes[:limit-len(suffix)]) + suffix
		}
	}
	return string(runes[:limit])
}
