package nutclient

import (
	"strings"
	"unicode"
)

// split cuts a protocol line into words. A word may be quoted; a backslash
// keeps the next character as it is, inside quotes or not.
func split(line string) ([]string, error) {
	var (
		words  []string
		word   strings.Builder
		inWord bool
		quoted bool
	)
	flush := func() {
		words = append(words, word.String())
		word.Reset()
		inWord = false
	}
	escaped := false
	for _, r := range line {
		switch {
		case escaped:
			word.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped, inWord = true, true
		case quoted:
			if r == '"' {
				quoted = false
				flush()
			} else {
				word.WriteRune(r)
			}
		case r == '"' && !inWord:
			quoted, inWord = true, true
		case r == ' ' || r == '\t':
			if inWord {
				flush()
			}
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	if quoted || escaped {
		return nil, protocolError("unterminated word")
	}
	if inWord {
		flush()
	}
	return words, nil
}

var quoter = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

func quote(value string) string { return `"` + quoter.Replace(value) + `"` }

// checkText refuses what would end the line, and with it start a second request.
func checkText(value string) error {
	if strings.ContainsFunc(value, unicode.IsControl) {
		return ErrInvalidArgument
	}
	return nil
}

// ValidName reports whether a device, variable or command name can be sent as a
// bare word.
func ValidName(name string) bool {
	return name != "" && len(name) <= 256 && !strings.ContainsFunc(name, func(r rune) bool {
		return unicode.IsControl(r) || unicode.IsSpace(r) || strings.ContainsRune("\"\\#=", r)
	})
}

func checkNames(names ...string) error {
	for _, n := range names {
		if !ValidName(n) {
			return ErrInvalidArgument
		}
	}
	return nil
}
