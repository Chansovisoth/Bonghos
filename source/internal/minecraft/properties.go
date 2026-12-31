package minecraft

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Edition selects the server.properties dialect. Java follows
// java.util.Properties semantics (escapes, \uXXXX, ':' or whitespace
// separators, odd-backslash line continuation). Bedrock Dedicated Server
// reads plain key=value lines: values are literal, a trailing backslash is
// part of the value, and there is no escape processing. Parsing one
// edition with the other's rules silently corrupts values such as a MOTD
// containing a backslash, so the dialect is explicit everywhere.
type Edition string

const (
	EditionJava    Edition = "java"
	EditionBedrock Edition = "bedrock"
)

// PropertyEntry is one physical entry. Raw holds the original physical
// lines (without their line endings) so untouched entries round-trip
// byte-for-byte, including comments, duplicates and formatting.
type PropertyEntry struct {
	Key     string // decoded key; empty for comment/blank lines
	Value   string // decoded value
	Comment bool
	Raw     []string
	ending  string // line ending of the last physical line ("\n", "\r\n" or "")
}

// PropertiesFile is a lossless view of a properties file.
type PropertiesFile struct {
	Edition Edition
	Entries []PropertyEntry
}

// ParseProperties parses data losslessly for the given edition.
func ParseProperties(data []byte, edition Edition) *PropertiesFile {
	if edition != EditionBedrock {
		edition = EditionJava
	}
	f := &PropertiesFile{Edition: edition}
	lines := splitPropertyLines(string(data))
	for i := 0; i < len(lines); {
		raw := []string{lines[i].text}
		ending := lines[i].ending
		logical := lines[i].text
		i++
		if edition == EditionJava {
			for oddTrailingBackslashes(logical) && i < len(lines) {
				logical = logical[:len(logical)-1] + strings.TrimLeft(lines[i].text, " \t\f")
				raw = append(raw, lines[i].text)
				ending = lines[i].ending
				i++
			}
		}
		entry := PropertyEntry{Raw: raw, ending: ending}
		trimmed := strings.TrimLeft(logical, " \t\f")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "!") {
			entry.Comment = true
			f.Entries = append(f.Entries, entry)
			continue
		}
		if edition == EditionBedrock {
			key, value, ok := strings.Cut(trimmed, "=")
			if !ok {
				entry.Comment = true // preserve unrecognised lines verbatim
				f.Entries = append(f.Entries, entry)
				continue
			}
			entry.Key = strings.TrimSpace(key)
			entry.Value = strings.TrimSpace(value)
		} else {
			entry.Key, entry.Value = parseJavaProperty(trimmed)
		}
		f.Entries = append(f.Entries, entry)
	}
	return f
}

type propertyLine struct{ text, ending string }

func splitPropertyLines(data string) []propertyLine {
	var lines []propertyLine
	for len(data) > 0 {
		i := strings.IndexByte(data, '\n')
		if i < 0 {
			lines = append(lines, propertyLine{data, ""})
			break
		}
		text, ending := data[:i], "\n"
		if strings.HasSuffix(text, "\r") {
			text, ending = text[:len(text)-1], "\r\n"
		}
		lines = append(lines, propertyLine{text, ending})
		data = data[i+1:]
	}
	return lines
}

func oddTrailingBackslashes(s string) bool {
	n := 0
	for n < len(s) && s[len(s)-1-n] == '\\' {
		n++
	}
	return n%2 == 1
}

// parseJavaProperty splits one logical line per java.util.Properties:
// the key ends at the first unescaped '=', ':' or whitespace; following
// whitespace and one optional separator are skipped.
func parseJavaProperty(line string) (string, string) {
	i := 0
	for i < len(line) {
		c := line[i]
		if c == '\\' {
			i += 2
			continue
		}
		if c == '=' || c == ':' || c == ' ' || c == '\t' || c == '\f' {
			break
		}
		i++
	}
	key := decodeJavaEscapes(line[:min(i, len(line))])
	rest := ""
	if i < len(line) {
		rest = line[i:]
	}
	rest = strings.TrimLeft(rest, " \t\f")
	if strings.HasPrefix(rest, "=") || strings.HasPrefix(rest, ":") {
		rest = strings.TrimLeft(rest[1:], " \t\f")
	}
	return key, decodeJavaEscapes(rest)
}

func decodeJavaEscapes(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'u':
			// Java allows repeated u: \uuXXXX.
			for i+1 < len(s) && s[i+1] == 'u' {
				i++
			}
			if i+4 < len(s) {
				if n, err := strconv.ParseUint(s[i+1:i+5], 16, 32); err == nil {
					b.WriteRune(rune(n))
					i += 4
					continue
				}
			}
			b.WriteString("\\u")
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case 'f':
			b.WriteByte('\f')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func encodeJavaValue(value string) string {
	var b strings.Builder
	for i, r := range value {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\f':
			b.WriteString(`\f`)
		case r == '=' || r == ':' || r == '#' || r == '!':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == ' ' && i == 0:
			b.WriteString(`\ `)
		case unicode.IsControl(r):
			// Exactly four hex digits, emitted directly. A second
			// padding pass over the encoded text cannot tell a real
			// control escape from a literal backslash-u in the value
			// (\\u41) and rewrites the latter, corrupting it.
			b.WriteString(`\u`)
			b.WriteString(strconv.FormatInt(int64(r)+0x10000, 16)[1:])
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Map returns effective values; the last duplicate wins, matching both
// java.util.Properties and BDS.
func (f *PropertiesFile) Map() map[string]string {
	out := map[string]string{}
	for _, e := range f.Entries {
		if !e.Comment && e.Key != "" {
			out[e.Key] = e.Value
		}
	}
	return out
}

// Get returns the effective value and whether the key exists.
func (f *PropertiesFile) Get(key string) (string, bool) {
	value, ok := "", false
	for _, e := range f.Entries {
		if !e.Comment && e.Key == key {
			value, ok = e.Value, true
		}
	}
	return value, ok
}

// Set updates the effective (last) occurrence in place, preserving every
// other line byte-for-byte, or appends the key. Duplicate earlier
// occurrences stay untouched and remain shadowed, exactly as the game
// reads them.
func (f *PropertiesFile) Set(key, value string) error {
	if !propertyName.MatchString(key) || !utf8.ValidString(value) {
		return errors.New("expected a property name and a valid value")
	}
	if f.Edition == EditionBedrock && strings.ContainsAny(value, "\r\n") {
		return errors.New("Bedrock property values must be a single line")
	}
	line := key + "=" + value
	if f.Edition == EditionJava {
		line = key + "=" + encodeJavaValue(value)
	}
	last := -1
	for i, e := range f.Entries {
		if !e.Comment && e.Key == key {
			last = i
		}
	}
	if last >= 0 {
		f.Entries[last].Value = value
		f.Entries[last].Raw = []string{line}
		return nil
	}
	ending := "\n"
	if n := len(f.Entries); n > 0 && f.Entries[n-1].ending == "" {
		f.Entries[n-1].ending = "\n"
	}
	f.Entries = append(f.Entries, PropertyEntry{Key: key, Value: value, Raw: []string{line}, ending: ending})
	return nil
}

// Delete removes every occurrence of key, preserving all other lines.
func (f *PropertiesFile) Delete(key string) {
	kept := f.Entries[:0]
	for _, e := range f.Entries {
		if e.Comment || e.Key != key {
			kept = append(kept, e)
		}
	}
	f.Entries = kept
}

// Bytes renders the file; untouched entries are byte-identical to input.
func (f *PropertiesFile) Bytes() []byte {
	var b strings.Builder
	for _, e := range f.Entries {
		for i, raw := range e.Raw {
			b.WriteString(raw)
			if i < len(e.Raw)-1 {
				b.WriteString("\n")
			}
		}
		b.WriteString(e.ending)
	}
	return []byte(b.String())
}
