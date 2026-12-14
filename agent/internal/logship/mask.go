// Package logship collects log lines (journald, Docker), masks secrets, spools
// them on disk and ships them to the server. The cursor of a source only moves
// after the server acknowledged the batch holding its lines (HTTP 204), so a
// crash or an outage re-sends rather than loses.
package logship

import "regexp"

type maskRule struct {
	re   *regexp.Regexp
	repl string
}

// maskRules run in order on every message before it leaves the host. They
// target secrets that commonly end up in logs; they are a safety net, not a
// guarantee, and are deliberately conservative so ordinary sshd/sudo lines
// ("Failed password for root") stay intact.
var maskRules = []maskRule{
	{regexp.MustCompile(`(?i)(authorization:\s*(?:bearer|basic|token)\s+)\S+`), "${1}***"},
	{regexp.MustCompile(`(?i)\b((?:pass(?:word|wd)?|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|client[_-]?secret)["']?\s*[=:]\s*["']?)[^\s"',;&]+`), "${1}***"},
	{regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://[^/\s:@]+:)[^@\s/]+@`), "${1}***@"},
	{regexp.MustCompile(`\bssk_[A-Za-z0-9]{8}_[A-Za-z0-9_-]+`), "ssk_***"},
	{regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`), "AKIA***"},
	{regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}`), "gh*_***"},
	{regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}`), "glpat-***"},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{5,}`), "jwt.***"},
}

// Mask redacts known secret shapes from a log message.
func Mask(msg string) string {
	for _, r := range maskRules {
		msg = r.re.ReplaceAllString(msg, r.repl)
	}
	return msg
}
