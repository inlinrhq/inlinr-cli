package deps

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/inlinrhq/inlinr-cli/internal/gitctx"
)

var (
	jsonString = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	// `lib@^1.0.0`: the name, then the range. No `:` in a name, so an address
	// alone (`github:me:token@a/b`) is not one.
	named = regexp.MustCompile(`^(\s*(?:@[\w.~-]+/)?[\w.~-]+(?:@|\s+))(.+)$`)
)

// CleanEntry returns what an assistant passes for a package (`lib@range`, an
// address alone, several on lines or behind commas, a whole package.json)
// with no secret in its addresses.
func CleanEntry(entry string) string {
	if strings.HasPrefix(strings.TrimSpace(entry), "{") {
		return string(CleanBlock([]byte(entry)))
	}
	lines := strings.Split(entry, "\n")
	for i, line := range lines {
		// Before the commas: one can be part of a password.
		if strings.Contains(line, "://") && len(line) <= gitctx.MaxRange {
			line = gitctx.WithoutRangeSecrets(line)
		}
		items := strings.Split(line, ",")
		for j, item := range items {
			if m := named.FindStringSubmatch(item); m != nil {
				items[j] = m[1] + gitctx.WithoutRangeSecrets(m[2])
			} else {
				items[j] = gitctx.WithoutRangeSecrets(item)
			}
		}
		lines[i] = strings.Join(items, ",")
	}
	return strings.Join(lines, "\n")
}

// CleanBlock returns a block of a package.json with no secret in its
// addresses. String by string, so the order of the keys stays as written.
func CleanBlock(raw json.RawMessage) json.RawMessage {
	return jsonString.ReplaceAllFunc(raw, func(lit []byte) []byte {
		var s string
		if json.Unmarshal(lit, &s) != nil {
			return lit
		}
		clean := gitctx.WithoutRangeSecrets(s)
		if clean == strings.TrimSpace(s) {
			return lit
		}
		out, err := json.Marshal(clean)
		if err != nil {
			return lit
		}
		return out
	})
}

// workspaceKeys are the parts of pnpm-workspace.yaml the server reads. The
// rest (registries, overrides, comments) stays on the machine.
var workspaceKeys = map[string]bool{"packages": true, "catalog": true, "catalogs": true}

// cleanWorkspace keeps those parts, one `- item` or `key: value` a line, with
// no secret in their addresses.
func cleanWorkspace(text string) string {
	var out strings.Builder
	keep := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(withoutComment(line), " \t\r")
		body := strings.TrimLeft(line, " \t")
		if body == "" {
			continue
		}
		indent := line[:len(line)-len(body)]
		if item, ok := strings.CutPrefix(body, "- "); ok {
			if keep {
				out.WriteString(indent + "- " + cleanScalar(item) + "\n")
			}
			continue
		}
		key, value, ok := splitKey(body)
		if indent == "" {
			keep = ok && workspaceKeys[strings.Trim(key, `'"`)]
		}
		if !keep || !ok || strings.HasPrefix(value, "{") {
			continue
		}
		out.WriteString(indent + key + ":")
		if value != "" {
			out.WriteString(" " + cleanScalar(value))
		}
		out.WriteString("\n")
	}
	return out.String()
}

func cleanScalar(value string) string {
	value = strings.TrimSpace(value)
	plain := value
	if n := len(value); n >= 2 && (value[0] == '\'' || value[0] == '"') && value[n-1] == value[0] {
		plain = value[1 : n-1]
	}
	if clean := gitctx.WithoutRangeSecrets(plain); clean != strings.TrimSpace(plain) {
		return strconv.Quote(clean)
	}
	return value
}

// unquoted returns the first index outside quotes where at says yes, or -1.
func unquoted(s string, at func(i int) bool) int {
	var quote byte
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case at(i):
			return i
		case c == '\'' || c == '"':
			quote = c
		}
	}
	return -1
}

func withoutComment(line string) string {
	i := unquoted(line, func(i int) bool {
		return line[i] == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t')
	})
	if i < 0 {
		return line
	}
	return line[:i]
}

func splitKey(body string) (key, value string, ok bool) {
	i := unquoted(body, func(i int) bool {
		return body[i] == ':' && (i == len(body)-1 || body[i+1] == ' ')
	})
	if i < 0 {
		return "", "", false
	}
	return body[:i], strings.TrimSpace(body[i+1:]), true
}
