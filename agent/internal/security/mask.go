package security

import "regexp"

type maskRule struct {
	re   *regexp.Regexp
	repl string
}

// maskRules run in order on free text. They target the shapes secrets commonly
// take; they are a safety net, not a guarantee, and stay conservative so
// ordinary lines ("Failed password for root") are left intact.
var maskRules = []maskRule{
	{regexp.MustCompile(`(?i)(authorization:\s*(?:bearer|basic|token)\s+)\S+`), "${1}***"},
	{regexp.MustCompile(`(?i)\b((?:pass(?:word|wd)?|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|client[_-]?secret)["']?\s*[=:]\s*["']?)[^\s"',;&]+`), "${1}***"},
	{regexp.MustCompile(`(?i)(--?[a-z0-9-]*(?:requirepass|password|passwd|secret|token|api-?key)[a-z0-9-]*\s+["']?)[^\s"'-][^\s"']*`), "${1}***"},
	// The user part may be empty (redis://:password@host) and an unescaped "@"
	// may sit inside the password, hence the match up to the last one.
	{regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://[^/\s:@"']*:)[^\s/"']+@`), "${1}***@"},
	{regexp.MustCompile(`([\w.-]+:)[^\s/"':]+(@(?:tcp|unix)\()`), "${1}***${2}"},
	{regexp.MustCompile(`\b(ss[ki])_[A-Za-z0-9]{8}_[A-Za-z0-9_-]+`), "${1}_***"},
	{regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`), "AKIA***"},
	{regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}`), "gh*_***"},
	{regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}`), "glpat-***"},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{5,}`), "jwt.***"},
}

// MaskText redacts known secret shapes inside a value or a message, whatever
// the name of the field that holds it.
func MaskText(s string) string {
	for _, r := range maskRules {
		s = r.re.ReplaceAllString(s, r.repl)
	}
	return s
}
