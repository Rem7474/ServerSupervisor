// Package inventory reads which versions are installed on the machine and
// pushes them to the server.
//
// It is separate from the periodic report: it has its own token, which opens
// one route, and the server's answer never carries anything to do. Every
// command it runs is a constant of this package, without a shell, bounded in
// time and output. It never sends environment variables, compose files or any
// other configuration. What cannot be read is reported as unknown, with the
// reason; it is never guessed.
package inventory

import "time"

// Report is the body of POST /api/agent/inventory. The JSON tags are pinned by
// protocol/agent_inventory.golden.json.
type Report struct {
	Schema       int       `json:"schema"`
	AgentVersion string    `json:"agent_version"`
	Sections     []Section `json:"sections"`
	// timedOut: a section ran out of time and is worth reading again.
	timedOut bool
}

// Section is one part of the inventory, read and dated on its own.
type Section struct {
	Name        string      `json:"name"`
	Status      string      `json:"status"`
	Reason      string      `json:"reason,omitempty"`
	Source      string      `json:"source"`
	CollectedAt time.Time   `json:"collected_at"`
	Details     Details     `json:"details"`
	Components  []Component `json:"components,omitempty"`
}

// Details holds the facts of a section that are not versions.
type Details struct {
	RebootRequired *bool      `json:"reboot_required,omitempty"`
	RebootPackages []string   `json:"reboot_packages,omitempty"`
	ListsUpdatedAt *time.Time `json:"lists_updated_at,omitempty"`
	SharedKernel   bool       `json:"shared_kernel,omitempty"`
}

// Component is one installed thing. An empty Version means unknown and comes
// with UnknownReason.
type Component struct {
	Kind             string `json:"kind"`
	Scope            string `json:"scope,omitempty"`
	Name             string `json:"name"`
	Arch             string `json:"arch,omitempty"`
	Version          string `json:"version,omitempty"`
	UnknownReason    string `json:"unknown_reason,omitempty"`
	InstalledVersion string `json:"installed_version,omitempty"`
	Image            string `json:"image,omitempty"`
	Tag              string `json:"tag,omitempty"`
	Digest           string `json:"digest,omitempty"`
}

const (
	schemaVersion = 1

	statusOK            = "ok"
	statusUnknown       = "unknown"
	statusNotApplicable = "not_applicable"

	maxValue = 256
	maxImage = 512
)
