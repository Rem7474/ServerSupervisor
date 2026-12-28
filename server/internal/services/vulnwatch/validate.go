package vulnwatch

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
)

const (
	maxIdentifiers  = 20
	maxIdentifier   = 64
	maxProduct      = 120
	maxLocation     = 200
	maxVersion      = 200
	maxStatusReason = 500
	maxAction       = 2000
	maxSources      = 10
	maxSource       = 500
	maxMachines     = 50
	maxHostID       = 64
	maxVerdict      = 300
	maxNotVerified  = 50
	maxNotVerifiedL = 300
	maxUndetailed   = 100_000
	maxContext      = 20_000
	maxRiskReason   = 500
	maxComment      = 2000
	// maxReviewYears bounds how far a review of an accepted risk can be put off.
	maxReviewYears = 5
	maxPulls       = 20
)

var (
	priorities = []string{models.VulnP0, models.VulnP1, models.VulnP2, models.VulnP3}
	statuses   = []string{models.VulnOpen, models.VulnToCheck, models.VulnFixed, models.VulnNotAffected}

	identifierPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]+$`)
)

func invalid(format string, args ...any) error {
	return apperr.Validation(fmt.Sprintf(format, args...))
}

// CheckText is the rule of every text an MCP client writes, for the other
// records it keeps.
func CheckText(field, s string, limit int, allowed string) error {
	return checkText(field, s, limit, allowed)
}

// checkText bounds a text and refuses what could disguise it: control
// characters, and the invisible or direction-changing ones. allowed names the
// control characters the field legitimately holds.
func checkText(field, s string, limit int, allowed string) error {
	if !utf8.ValidString(s) {
		return invalid("%s is not valid UTF-8", field)
	}
	if utf8.RuneCountInString(s) > limit {
		return invalid("%s is longer than %d characters", field, limit)
	}
	hidden := func(r rune) bool {
		return !strings.ContainsRune(allowed, r) && (unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp))
	}
	if strings.ContainsFunc(s, hidden) {
		return invalid("%s holds control or invisible characters", field)
	}
	return nil
}

// cleanLine normalizes a single-line value in place; nil is left alone.
func cleanLine(field string, s *string, limit int) error {
	if s == nil {
		return nil
	}
	*s = strings.TrimSpace(*s)
	return checkText(field, *s, limit, "")
}

func cleanBlock(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// productKey is how two writes recognise the same product.
func productKey(product string) string {
	return strings.ToLower(strings.Join(strings.Fields(product), " "))
}

func checkSource(s string) error {
	if err := checkText("source", s, maxSource, ""); err != nil {
		return err
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsFunc(s, unicode.IsSpace) {
		return invalid("sources must be absolute https addresses, without user or password")
	}
	return nil
}

// clean validates an input and normalizes it: trimmed texts, identifiers in
// upper case and without duplicates.
func (in *ItemInput) clean() error {
	identifiers := make([]string, 0, len(in.Identifiers))
	for _, id := range in.Identifiers {
		id = strings.TrimSpace(id)
		if len(id) > maxIdentifier || !identifierPattern.MatchString(id) {
			return invalid("an identifier is 1 to %d letters, digits and . _ : -", maxIdentifier)
		}
		if id = strings.ToUpper(id); !slices.Contains(identifiers, id) {
			identifiers = append(identifiers, id)
		}
	}
	if len(identifiers) > maxIdentifiers {
		return invalid("%d identifiers at most", maxIdentifiers)
	}
	in.Identifiers = identifiers

	for _, f := range []struct {
		name  string
		value *string
		limit int
	}{
		{"product", in.Product, maxProduct}, {"location", in.Location, maxLocation}, {"status_reason", in.StatusReason, maxStatusReason},
		{"installed_version", in.InstalledVersion, maxVersion}, {"fixed_version", in.FixedVersion, maxVersion},
	} {
		if err := cleanLine(f.name, f.value, f.limit); err != nil {
			return err
		}
	}
	if in.Product != nil && *in.Product == "" {
		return invalid("product is empty")
	}
	if in.Priority != nil && !slices.Contains(priorities, *in.Priority) {
		return invalid("priority must be one of %s", strings.Join(priorities, ", "))
	}
	if in.Status != nil && !slices.Contains(statuses, *in.Status) {
		return invalid("status must be one of %s", strings.Join(statuses, ", "))
	}
	if in.Action != nil {
		*in.Action = strings.TrimSpace(cleanBlock(*in.Action))
		if err := checkText("action", *in.Action, maxAction, "\n"); err != nil {
			return err
		}
	}
	if in.Sources != nil {
		if len(*in.Sources) > maxSources {
			return invalid("%d sources at most", maxSources)
		}
		for _, s := range *in.Sources {
			if err := checkSource(s); err != nil {
				return err
			}
		}
	}
	if in.PullRequests != nil {
		ids := slices.Clone(*in.PullRequests)
		slices.Sort(ids)
		ids = slices.Compact(ids)
		if len(ids) > maxPulls {
			return invalid("%d pull requests at most", maxPulls)
		}
		in.PullRequests = &ids
	}
	if in.Machines != nil {
		return cleanMachines(*in.Machines)
	}
	return nil
}

func cleanMachines(machines []MachineInput) error {
	if len(machines) > maxMachines {
		return invalid("%d machines at most", maxMachines)
	}
	seen := map[string]bool{}
	for i := range machines {
		m := &machines[i]
		if m.HostID == "" || utf8.RuneCountInString(m.HostID) > maxHostID || checkText("host_id", m.HostID, maxHostID, "") != nil {
			return invalid("each machine needs the host_id given by list_hosts")
		}
		if seen[m.HostID] {
			return invalid("machine %s is listed twice", m.HostID)
		}
		seen[m.HostID] = true
		if err := cleanLine("installed_version", &m.InstalledVersion, maxVersion); err != nil {
			return err
		}
	}
	return nil
}
