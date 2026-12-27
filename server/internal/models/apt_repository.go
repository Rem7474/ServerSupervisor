package models

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

// Kinds of apt repository problem an agent reports, mirroring
// agent/internal/aptrepo.
const (
	AptKindWrongSuite  = "wrong_suite"
	AptKindReleaseInfo = "release_info_changed"
	AptKindSignature   = "signature"
	AptKindNotFound    = "not_found"
	AptKindNetwork     = "network"
	AptKindFailed      = "update_failed"
	AptKindStaleLists  = "stale_lists"
)

// Corrections an agent can apply, a closed set: with a problem identifier, one
// of these is everything the server ever tells an agent to do to a repository.
const (
	AptFixReplaceSuite      = "replace_suite"
	AptFixDisable           = "disable"
	AptFixAcceptReleaseInfo = "accept_release_info"
)

// AptRepositoryAction is the apt command action that applies a correction.
const AptRepositoryAction = "repair_repository"

var (
	aptKinds = []string{AptKindWrongSuite, AptKindReleaseInfo, AptKindSignature, AptKindNotFound,
		AptKindNetwork, AptKindFailed, AptKindStaleLists}
	aptFixes     = []string{AptFixReplaceSuite, AptFixDisable, AptFixAcceptReleaseInfo}
	aptProblemID = regexp.MustCompile(`^[0-9a-f]{16}$`)
	aptUserinfo  = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^/\s"']*@`)
)

// ValidAptRepositoryRequest reports that a problem identifier and a correction
// have the only shapes an agent accepts.
func ValidAptRepositoryRequest(problemID, fix string) bool {
	return aptProblemID.MatchString(problemID) && slices.Contains(aptFixes, fix)
}

// AptRepositoryFixRequest is the body of POST /hosts/:id/apt/repositories/fix.
type AptRepositoryFixRequest struct {
	ProblemID string `json:"problem_id" binding:"required"`
	Fix       string `json:"fix" binding:"required"`
}

// AptRepositoryChange is one release field a repository publishes with a new value.
type AptRepositoryChange struct {
	Field string `json:"field"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

// AptRepositoryProblem is one repository that cannot be relied on.
type AptRepositoryProblem struct {
	ID             string                `json:"id"`
	Kind           string                `json:"kind"`
	Repository     string                `json:"repository"` // URI without credentials
	Suite          string                `json:"suite"`
	Expected       string                `json:"expected,omitempty"`  // codename of the machine
	NewSuite       string                `json:"new_suite,omitempty"` // what replace_suite writes
	Message        string                `json:"message,omitempty"`   // apt's own words
	Changes        []AptRepositoryChange `json:"changes,omitempty"`
	ListsUpdatedAt *time.Time            `json:"lists_updated_at,omitempty"`
	Files          []string              `json:"files,omitempty"`
	Fix            string                `json:"fix,omitempty"`
}

// AptRepositoryReport is a whole reading of the repositories of a machine.
type AptRepositoryReport struct {
	Problems []AptRepositoryProblem `json:"problems"`
}

const (
	maxAptProblems = 50
	maxAptItems    = 20
)

// Bounded returns the report as it may be stored and shown: an agent is not
// trusted to have limited what it sends.
func (r AptRepositoryReport) Bounded() []AptRepositoryProblem {
	out := []AptRepositoryProblem{}
	for _, p := range r.Problems {
		if len(out) == maxAptProblems {
			break
		}
		if !aptProblemID.MatchString(p.ID) || !slices.Contains(aptKinds, p.Kind) {
			continue
		}
		p.Repository = aptText(p.Repository, 500)
		p.Suite = aptText(p.Suite, 200)
		p.Expected = aptText(p.Expected, 100)
		p.NewSuite = aptText(p.NewSuite, 200)
		p.Message = aptText(p.Message, 500)
		if !slices.Contains(aptFixes, p.Fix) {
			p.Fix = ""
		}
		changes := p.Changes[:min(len(p.Changes), maxAptItems)]
		p.Changes = nil
		for _, c := range changes {
			p.Changes = append(p.Changes, AptRepositoryChange{aptText(c.Field, 50), aptText(c.Old, 200), aptText(c.New, 200)})
		}
		files := p.Files[:min(len(p.Files), maxAptItems)]
		p.Files = nil
		for _, f := range files {
			p.Files = append(p.Files, aptText(f, 300))
		}
		out = append(out, p)
	}
	return out
}

// aptText makes one line of bounded length without any credential in an address.
func aptText(s string, limit int) string {
	s = aptUserinfo.ReplaceAllString(strings.ToValidUTF8(s, "?"), "${1}")
	r := []rune(strings.Map(func(c rune) rune {
		if c < 0x20 || (c >= 0x7f && c < 0xa0) {
			return ' '
		}
		return c
	}, s))
	return strings.TrimSpace(string(r[:min(len(r), limit)]))
}
