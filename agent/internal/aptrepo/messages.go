package aptrepo

import (
	"regexp"
	"slices"
	"strings"
)

// aptError is what the last "apt-get update" said of one repository.
type aptError struct {
	Kind    string        `json:"kind"`
	Message string        `json:"message"`
	Changes []FieldChange `json:"changes,omitempty"`
	// Missing lists the configured components the repository does not have;
	// ComponentOnly says that nothing else is wrong with it.
	Missing       []string `json:"missing,omitempty"`
	ComponentOnly bool     `json:"component_only,omitempty"`
}

var (
	changedRe = regexp.MustCompile(`changed its '([A-Za-z-]+)' value from '(.*?)' to '(.*)'`)
	errLineRe = regexp.MustCompile(`^Err:\d+ (.*)$`)
	// apt prints the status code, two spaces, then whatever reason phrase the
	// server chose.
	notFoundRe  = regexp.MustCompile(`(?m)(?:^\s*|\s{2})404(?:\s|$)`)
	componentRe = regexp.MustCompile(`doesn't have the component '([^']*)'`)
)

// warnsOfFailure reports that a "W:" line says apt could not use a repository.
// apt also warns about repositories that work, a key kept in the legacy keyring
// or a weak algorithm for instance.
func warnsOfFailure(msg string) bool {
	return changedRe.MatchString(msg) || slices.ContainsFunc([]string{
		"Failed to fetch", "Failed to download", "not updated", "previous index files", "will not be applied",
		"GPG error", "NO_PUBKEY", "EXPKEYSIG", "REVKEYSIG", "signatures were invalid", "couldn't be verified",
		"Release file", "is not signed", "is no longer signed",
	}, func(p string) bool { return strings.Contains(msg, p) })
}

// updateRan reports that the output is the one of an update that looked at the
// repositories: one stopped by a lock says nothing about them.
func updateRan(out string) bool {
	for line := range strings.Lines(out) {
		for _, p := range []string{"Hit:", "Get:", "Ign:", "Err:"} {
			if strings.HasPrefix(line, p) {
				return true
			}
		}
	}
	return false
}

// mentions returns the key of the repository a line is about, the one with the
// longest address when several match.
func mentions(line string, repos []repo) string {
	best, key := 0, ""
	for _, r := range repos {
		for _, form := range []string{r.URI + " " + r.Suite + " ", r.URI + " " + r.Suite + "/", r.base} {
			if form != "" && len(form) > best && strings.Contains(line+" ", form) {
				best, key = len(form), r.key()
			}
		}
	}
	return key
}

// severity orders the classes of error of one repository.
var severity = []string{KindReleaseInfo, KindNotFound, KindSignature, KindNetwork, KindFailed}

func classify(line string) string {
	has := func(parts ...string) bool {
		return slices.ContainsFunc(parts, func(p string) bool { return strings.Contains(line, p) })
	}
	switch {
	case changedRe.MatchString(line):
		return KindReleaseInfo
	case notFoundRe.MatchString(line):
		return KindNotFound
	case has("GPG error", "NO_PUBKEY", "EXPKEYSIG", "REVKEYSIG", "signatures were invalid", "couldn't be verified"):
		return KindSignature
	case has("Could not resolve", "Could not connect", "Unable to connect", "Connection failed", "Connection timed out",
		"Temporary failure resolving", "Could not handshake", "Network is unreachable", "No route to host", "Connection reset"):
		return KindNetwork
	// Follows from whatever else was said of the repository: not an answer of
	// its own unless there is nothing else.
	case has("is not signed", "is no longer signed", "does not have a Release file"):
		return ""
	}
	return KindFailed
}

// parseUpdate classifies the errors and warnings of an update by repository.
func parseUpdate(out string, repos []repo) map[string]aptError {
	type found struct {
		aptError
		unsigned string
		other    bool // something else than a missing component
	}
	all := map[string]*found{}
	add := func(key, line, message string) {
		if key == "" {
			return
		}
		f := all[key]
		if f == nil {
			f = &found{}
			all[key] = f
		}
		if m := componentRe.FindStringSubmatch(line); m != nil {
			f.Missing = append(f.Missing, sanitize(m[1], maxField))
		} else {
			f.other = true
		}
		if m := changedRe.FindStringSubmatch(line); m != nil {
			c := FieldChange{Field: m[1], Old: sanitize(m[2], maxField), New: sanitize(m[3], maxField)}
			if !slices.Contains(f.Changes, c) {
				f.Changes = append(f.Changes, c)
			}
		}
		kind := classify(line)
		if kind == "" {
			if f.unsigned == "" && !strings.Contains(line, "Release file") {
				f.unsigned = message
			} else if f.Kind == "" {
				f.Message = sanitize(message, maxMessage)
			}
			return
		}
		if f.Kind == "" || slices.Index(severity, kind) < slices.Index(severity, f.Kind) {
			f.Kind, f.Message = kind, sanitize(message, maxMessage)
		}
	}

	pending := "" // repository of the last "Err:" line, its reason is indented below
	for raw := range strings.Lines(out) {
		line := strings.TrimRight(raw, "\r\n")
		if m := errLineRe.FindStringSubmatch(line); m != nil {
			pending = mentions(stripCredentials(m[1]), repos)
			continue
		}
		if pending != "" && strings.HasPrefix(line, "  ") {
			reason := strings.TrimSpace(line)
			add(pending, reason, reason)
			pending = ""
			continue
		}
		pending = ""
		for _, prefix := range []string{"E: ", "W: "} {
			if msg, ok := strings.CutPrefix(line, prefix); ok {
				msg = stripCredentials(msg)
				// A repeated declaration is said of a source file, not of what
				// it downloads.
				failure := prefix == "E: " || warnsOfFailure(msg) || componentRe.MatchString(msg)
				if failure && !strings.Contains(msg, "configured multiple times") {
					// What follows is written by the repository itself: it
					// must not say which repository the line is about.
					subject, _, _ := strings.Cut(msg, " changed its '")
					add(mentions(subject, repos), msg, msg)
				}
			}
		}
	}

	out2 := map[string]aptError{}
	for key, f := range all {
		if f.Kind == "" {
			switch {
			case f.unsigned != "":
				f.Kind, f.Message = KindSignature, sanitize(f.unsigned, maxMessage)
			default:
				f.Kind = KindFailed
			}
		}
		f.ComponentOnly = !f.other
		out2[key] = f.aptError
	}
	return out2
}
