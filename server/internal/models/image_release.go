package models

import "time"

// Server-side only: these never reach the interface (excluded in tygo.yaml).

// ImageRelease is what is known about the image behind one digest of one
// repository (image_releases).
type ImageRelease struct {
	Repository string // canonical: registry host and path
	Digest     string // without "sha256:"
	Version    string
	Source     string
	// RegistryTag is a real tag verified to name this digest, the only value
	// that may be handed to a deployment as a tag.
	RegistryTag     string
	Reason          string
	BuiltAt         *time.Time
	PlatformDigests []string
	RulesVersion    int
	ResolvedAt      time.Time
	RetryAfter      *time.Time
}

// InstalledImage is an image present on a machine: a container, or a container
// line of a standalone inventory.
type InstalledImage struct {
	Image   string
	Tag     string
	Digests []string
	Labels  map[string]string
	Env     map[string]string
}
