package aptrepo

import (
	"regexp"
	"strings"

	"github.com/serversupervisor/agent/internal/security"
)

const (
	maxMessage = 500
	maxField   = 200
)

var userinfo = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^/\s"']*@`)

// stripCredentials removes the user part of every address in s.
func stripCredentials(s string) string { return userinfo.ReplaceAllString(s, "${1}") }

// sanitize makes a value fit to be sent and logged: one line, bounded, without
// credential nor control character.
func sanitize(s string, limit int) string {
	s = security.MaskText(stripCredentials(strings.ToValidUTF8(s, "?")))
	r := []rune(strings.Map(func(c rune) rune {
		if c < 0x20 || (c >= 0x7f && c < 0xa0) {
			return ' '
		}
		return c
	}, s))
	if len(r) > limit {
		r = r[:limit]
	}
	return strings.TrimSpace(string(r))
}
