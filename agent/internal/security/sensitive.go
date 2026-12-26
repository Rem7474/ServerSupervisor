package security

import (
	"regexp"
	"strings"
)

// sensitivePatterns is the single authoritative list of key-name fragments that
// indicate a sensitive value (password, token, credential, etc.).
// Both env-var filtering and YAML redaction use this list so additions are
// never missed in one path but not the other.
var sensitivePatterns = []string{
	"password", "secret", "token", "key", "pass",
	"pwd", "credential", "auth", "private", "salt",
	"api_key", "apikey", "bearer", "jwt",
	// "swift" covers OpenStack Swift env vars (e.g. SWIFT_API_KEY, ST_AUTH)
	// used by Restic's Swift/OpenStack storage backend; most are already
	// caught by "key"/"auth" above, this closes the remaining gap.
	"swift",
}

// IsEnvKeySensitive reports whether an environment variable name should be
// redacted before sending to the server.
func IsEnvKeySensitive(key string) bool {
	lower := strings.ToLower(key)
	for _, p := range sensitivePatterns {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

// plainKey is a mapping key or variable name, as opposed to a path or an image
// reference that also contains a ":".
var plainKey = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

const redacted = " [REDACTED]"

// FilterYAML redacts secrets from a resolved compose file or an env-style
// listing: the value of a key whose name is sensitive (its multi-line block
// included), the argument that follows a sensitive command-line flag in a list,
// and any known secret shape inside the remaining values.
func FilterYAML(input string) string {
	var out []string
	blockIndent := -1 // indent of the sensitive key whose block is being dropped
	flagBefore := false
	for _, line := range strings.Split(input, "\n") {
		content := strings.TrimLeft(line, " ")
		indent := len(line) - len(content)
		if blockIndent >= 0 {
			if content == "" || indent > blockIndent {
				continue
			}
			blockIndent = -1
		}

		item, isItem := strings.CutPrefix(content, "- ")
		if isItem && flagBefore && !strings.HasPrefix(strings.Trim(item, `"'`), "-") {
			out = append(out, line[:indent]+"-"+redacted)
			flagBefore = false
			continue
		}
		arg := strings.Trim(item, `"'`)
		flagBefore = isItem && strings.HasPrefix(arg, "-") && !strings.ContainsAny(arg, "= ") && IsEnvKeySensitive(arg)

		if sep, value, ok := sensitiveAssignment(line); ok {
			out = append(out, line[:sep+1]+redacted)
			if v := strings.TrimSpace(value); strings.HasPrefix(v, "|") || strings.HasPrefix(v, ">") {
				blockIndent = indent
			}
			continue
		}
		out = append(out, MaskText(line))
	}
	return strings.Join(out, "\n")
}

// sensitiveAssignment reports whether the line assigns a value to a sensitive
// name, and where its separator is.
func sensitiveAssignment(line string) (sep int, value string, ok bool) {
	sep = strings.IndexAny(line, ":=")
	if sep < 0 {
		return 0, "", false
	}
	value = line[sep+1:]
	key := strings.Trim(line[:sep], ` -"'`)
	if strings.TrimSpace(value) != "" && plainKey.MatchString(key) && IsEnvKeySensitive(key) {
		return sep, value, true
	}
	lower := strings.ToLower(line)
	for _, p := range sensitivePatterns {
		if strings.Contains(lower, p+"=") || strings.Contains(lower, p+":") {
			return sep, value, true
		}
	}
	return 0, "", false
}
