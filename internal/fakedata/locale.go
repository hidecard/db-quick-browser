package fakedata

import (
	"fmt"
	"strconv"
	"strings"

	"dbquickbrowser/internal/model"
)

// LocaleData is one faker locale supplied by a declarative faker
// plugin (internal/plugin validates the manifest, then converts it
// to this shape). A nil *LocaleData is the built-in Myanmar
// generator. Lists may be empty except GivenNames/Cities (enforced
// by plugin validation); empty lists fall back to the built-in ones
// so a partial locale still generates every column kind.
//
// Patterns are a deliberately tiny DSL, not regex — there is no
// backtracking and nothing to execute:
//   - "#"  one random digit, "@" one random lowercase letter
//   - {given} {family} {city} {company} {word}  one random list entry
//   - {number}  a random integer 1-999 (house numbers etc.)
//
// Any other {…} token, a stray brace, a control character, or a
// pattern over 200 chars is rejected by ValidatePattern.
type LocaleData struct {
	Locale         string
	Name           string
	GivenNames     []string
	FamilyNames    []string
	Cities         []string
	CompanyWords   []string
	CompanyKinds   []string
	Words          []string
	PhonePattern   string
	AddressPattern string
	NamePattern    string
}

var patternTokens = map[string]bool{
	"given": true, "family": true, "city": true,
	"company": true, "word": true, "number": true,
}

// ValidatePattern checks one faker pattern against the DSL above.
// Empty is valid (the caller uses its default).
func ValidatePattern(pattern string) error {
	if len(pattern) > 200 {
		return model.NewError("invalid_plugin",
			"Faker pattern is longer than 200 characters", pattern[:40]+"…", false)
	}
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '{':
			end := strings.IndexByte(pattern[i:], '}')
			if end < 0 {
				return model.NewError("invalid_plugin",
					"Faker pattern has an unclosed { token", pattern, false)
			}
			token := pattern[i+1 : i+end]
			if !patternTokens[token] {
				return model.NewError("invalid_plugin",
					fmt.Sprintf("Unknown faker pattern token {%s}", token),
					"allowed: {given} {family} {city} {company} {word} {number}, # digit, @ letter", false)
			}
			i += end
		case '}':
			return model.NewError("invalid_plugin",
				"Faker pattern has a stray }", pattern, false)
		default:
			if pattern[i] < 0x20 || pattern[i] == 0x7f {
				return model.NewError("invalid_plugin",
					"Faker pattern contains a control character", "", false)
			}
		}
	}
	return nil
}

// renderPattern expands a validated pattern. seq >= 0 makes the
// result unique-ish for unique columns: the sequence is written
// into the rightmost # slots (zero-padded); when the pattern has
// too few # slots the sequence is appended instead. seq < 0 is the
// plain random form.
func (g *generator) renderPattern(pattern string, seq int) string {
	var b strings.Builder
	digitSlots := strings.Count(pattern, "#")
	seqDigits := ""
	if seq >= 0 {
		seqDigits = strconv.Itoa(seq + 1)
		if len(seqDigits) > digitSlots {
			// Not enough slots to encode uniqueness; append below.
			seqDigits = ""
		} else {
			seqDigits = strings.Repeat("0", digitSlots-len(seqDigits)) + seqDigits
		}
	}
	slot := 0
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '#':
			if seqDigits != "" {
				b.WriteByte(seqDigits[slot])
			} else {
				b.WriteByte("0123456789"[g.rng.IntN(10)])
			}
			slot++
		case '@':
			b.WriteByte("abcdefghijklmnopqrstuvwxyz"[g.rng.IntN(26)])
		case '{':
			end := strings.IndexByte(pattern[i:], '}')
			if end < 0 { // validated upstream; stay literal-safe
				b.WriteString(pattern[i:])
				i = len(pattern)
				continue
			}
			switch pattern[i+1 : i+end] {
			case "given":
				b.WriteString(g.givenName())
			case "family":
				b.WriteString(g.familyName())
			case "city":
				b.WriteString(g.cityName())
			case "company":
				b.WriteString(g.companyName())
			case "word":
				b.WriteString(g.pick(g.words()))
			case "number":
				b.WriteString(strconv.Itoa(1 + g.rng.IntN(999)))
			}
			i += end
		default:
			b.WriteByte(pattern[i])
		}
	}
	if seq >= 0 && seqDigits == "" {
		b.WriteString(strconv.Itoa(seq + 1))
	}
	return b.String()
}

// --- locale-aware list access (built-in Myanmar fallback) ---

func (g *generator) givenName() string {
	if g.locale != nil && len(g.locale.GivenNames) > 0 {
		return g.pick(g.locale.GivenNames)
	}
	return g.pick(myanmarGivenNames)
}

func (g *generator) familyName() string {
	if g.locale != nil && len(g.locale.FamilyNames) > 0 {
		return g.pick(g.locale.FamilyNames)
	}
	if g.locale != nil && len(g.locale.GivenNames) > 0 {
		return g.pick(g.locale.GivenNames)
	}
	return g.pick(myanmarNameParts)
}

func (g *generator) cityName() string {
	if g.locale != nil && len(g.locale.Cities) > 0 {
		return g.pick(g.locale.Cities)
	}
	return g.pick(myanmarCities)
}

func (g *generator) companyName() string {
	if g.locale != nil && len(g.locale.CompanyWords) > 0 {
		name := g.pick(g.locale.CompanyWords)
		if len(g.locale.CompanyKinds) > 0 {
			name += " " + g.pick(g.locale.CompanyKinds)
		}
		return name
	}
	return g.pick(companyWords) + " " + g.pick(companyKinds) + " Co., Ltd"
}

func (g *generator) words() []string {
	if g.locale != nil && len(g.locale.Words) > 0 {
		return g.locale.Words
	}
	return textWords
}

// asciiLocalPart reduces a name to an email-safe local part. Locale
// names in non-Latin scripts reduce to "" and the caller falls back
// to a word-list entry or "user", so emails stay valid.
func asciiLocalPart(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
