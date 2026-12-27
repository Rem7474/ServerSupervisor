// Package aptrepo reads the apt repositories of the machine, says which ones
// cannot be relied on, and corrects the ones that can be corrected from the
// type of their problem. There is no list of known repositories.
package aptrepo

import "time"

// Kinds of problem, one per repository, the most specific one first.
const (
	KindWrongSuite  = "wrong_suite"
	KindReleaseInfo = "release_info_changed"
	KindSignature   = "signature"
	KindNotFound    = "not_found"
	KindNetwork     = "network"
	KindFailed      = "update_failed"
	KindStaleLists  = "stale_lists"
)

// Corrections, a closed set. The server only ever names one of these.
const (
	FixReplaceSuite      = "replace_suite"
	FixDisable           = "disable"
	FixAcceptReleaseInfo = "accept_release_info"
)

// Problem is one repository that cannot be relied on. Nothing in it carries a
// credential.
type Problem struct {
	// ID covers what the correction would change: it differs as soon as the
	// repository, the fix or the values shown to the user do.
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Repository string `json:"repository"` // URI without credentials
	Suite      string `json:"suite"`
	// Expected is the codename of this machine, for wrong_suite.
	Expected string `json:"expected,omitempty"`
	// NewSuite is the suite replace_suite writes.
	NewSuite       string        `json:"new_suite,omitempty"`
	Message        string        `json:"message,omitempty"` // apt's own words, bounded
	Changes        []FieldChange `json:"changes,omitempty"`
	ListsUpdatedAt *time.Time    `json:"lists_updated_at,omitempty"`
	Files          []string      `json:"files,omitempty"` // source files declaring it
	Fix            string        `json:"fix,omitempty"`
}

// FieldChange is one release field a repository publishes with a new value.
type FieldChange struct {
	Field string `json:"field"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

// Report is the whole reading: an empty list means every repository is fine.
type Report struct {
	Problems []Problem `json:"problems"`
}
