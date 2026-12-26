package inventory

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
)

const (
	schemaVersion   = 1
	maxComponents   = 10000
	maxText         = 256
	maxImage        = 512
	maxRebootPkgs   = 200
	maxClockAhead   = 10 * time.Minute
	unknownFallback = "no reason given"
)

// sectionKinds is the closed list of sections and the kinds each may hold.
var sectionKinds = map[string][]string{
	models.InventorySectionOS:              {models.InventoryKindOS},
	models.InventorySectionKernel:          {models.InventoryKindKernel},
	models.InventorySectionReboot:          nil,
	models.InventorySectionSecurityUpdates: {models.InventoryKindSecurityUpdate},
	models.InventorySectionPackages:        {models.InventoryKindPackage},
	models.InventorySectionDocker:          {models.InventoryKindRuntime},
	models.InventorySectionContainers:      {models.InventoryKindContainer},
	models.InventorySectionApps:            {models.InventoryKindApp},
}

func invalid(format string, args ...any) error {
	return apperr.Validation("invalid inventory: " + fmt.Sprintf(format, args...))
}

// checkText refuses what an inventory never legitimately holds: control
// characters, invalid UTF-8 and oversized values. The content itself stays
// untrusted text, escaped or labelled as data wherever it is shown.
func checkText(field, s string, limit int) error {
	if utf8.RuneCountInString(s) > limit {
		return invalid("%s is longer than %d characters", field, limit)
	}
	if !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl) {
		return invalid("%s holds invalid characters", field)
	}
	return nil
}

type textField struct {
	name, value string
	limit       int
}

func checkTexts(fields ...textField) error {
	for _, f := range fields {
		if err := checkText(f.name, f.value, f.limit); err != nil {
			return err
		}
	}
	return nil
}

// Validate checks a whole report before anything is written, and fills the
// reason of an unknown that came without one.
func Validate(r *models.InventoryReport, now time.Time) error {
	if r.Schema != schemaVersion {
		return invalid("unsupported schema %d", r.Schema)
	}
	if err := checkText("agent_version", r.AgentVersion, 64); err != nil {
		return err
	}
	if len(r.Sections) == 0 {
		return invalid("no section")
	}
	seen := make(map[string]bool, len(r.Sections))
	total := 0
	for i := range r.Sections {
		s := &r.Sections[i]
		if seen[s.Name] {
			return invalid("section %q sent twice", s.Name)
		}
		seen[s.Name] = true
		if err := validateSection(s, now); err != nil {
			return err
		}
		if total += len(s.Components); total > maxComponents {
			return invalid("more than %d components", maxComponents)
		}
	}
	return nil
}

func validateSection(s *models.InventorySectionReport, now time.Time) error {
	kinds, known := sectionKinds[s.Name]
	if !known {
		return invalid("unknown section")
	}
	if s.CollectedAt.IsZero() || s.CollectedAt.After(now.Add(maxClockAhead)) {
		return invalid("section %s has no valid date, check the clock of the machine", s.Name)
	}
	if err := checkTexts(textField{"reason", s.Reason, maxText}, textField{"source", s.Source, maxText}); err != nil {
		return err
	}
	switch s.Status {
	case models.InventoryOK:
	case models.InventoryUnknown, models.InventoryNotApplicable:
		if len(s.Components) > 0 {
			return invalid("section %s is not ok but lists components", s.Name)
		}
		if s.Status == models.InventoryUnknown && s.Reason == "" {
			s.Reason = unknownFallback
		}
	default:
		return invalid("section %s has an invalid status", s.Name)
	}
	if len(s.Details.RebootPackages) > maxRebootPkgs {
		return invalid("too many packages asking for a reboot")
	}
	for _, p := range s.Details.RebootPackages {
		if err := checkText("reboot package", p, maxText); err != nil {
			return err
		}
	}
	keys := make(map[componentKey]bool, len(s.Components))
	for i := range s.Components {
		c := &s.Components[i]
		if err := validateComponent(c, kinds); err != nil {
			return err
		}
		k := keyOf(c.Kind, c.Scope, c.Name, c.Arch)
		if keys[k] {
			return invalid("%s %q listed twice", c.Kind, c.Name)
		}
		keys[k] = true
	}
	return nil
}

func validateComponent(c *models.InventoryComponentReport, kinds []string) error {
	allowed := false
	for _, k := range kinds {
		allowed = allowed || k == c.Kind
	}
	if !allowed {
		return invalid("component kind not expected in this section")
	}
	if c.Name == "" {
		return invalid("component without a name")
	}
	if c.Version == "" && c.UnknownReason == "" {
		c.UnknownReason = unknownFallback
	}
	if c.Version != "" && c.UnknownReason != "" {
		return invalid("%s has both a version and a reason for not having one", c.Kind)
	}
	return checkTexts(
		textField{"scope", c.Scope, maxText}, textField{"name", c.Name, maxText}, textField{"arch", c.Arch, 32},
		textField{"version", c.Version, maxText}, textField{"unknown_reason", c.UnknownReason, maxText},
		textField{"installed_version", c.InstalledVersion, maxText}, textField{"image", c.Image, maxImage},
		textField{"tag", c.Tag, maxText}, textField{"digest", c.Digest, maxText})
}
