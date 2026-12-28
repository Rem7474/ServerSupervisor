package vulnwatch

import (
	"slices"
	"strings"
	"testing"
)

func ptr[T any](v T) *T { return &v }

func TestCleanRefuses(t *testing.T) {
	many := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = "https://example.org/a"
		}
		return out
	}
	identifiers := make([]string, maxIdentifiers+1)
	for i := range identifiers {
		identifiers[i] = "CVE-2026-" + strings.Repeat("1", i+1)
	}
	for name, in := range map[string]ItemInput{
		"identifier with a space":   {Identifiers: []string{"CVE 2026"}},
		"identifier too long":       {Identifiers: []string{strings.Repeat("A", maxIdentifier+1)}},
		"too many identifiers":      {Identifiers: identifiers},
		"empty product":             {Product: ptr("   ")},
		"product too long":          {Product: ptr(strings.Repeat("é", maxProduct+1))},
		"newline in product":        {Product: ptr("a\nb")},
		"bidi override":             {Product: ptr("a\u202Eb")},
		"zero width space":          {Location: ptr("a\u200Bb")},
		"line separator":            {StatusReason: ptr("a\u2028b")},
		"tab in action":             {Action: ptr("a\tb")},
		"nul in action":             {Action: ptr("a\x00b")},
		"invalid utf-8":             {FixedVersion: ptr("\xff")},
		"unknown priority":          {Priority: ptr("P4")},
		"accepted is not a status":  {Status: ptr("accepted")},
		"http":                      {Sources: ptr([]string{"http://example.org"})},
		"javascript":                {Sources: ptr([]string{"javascript:alert(1)"})},
		"password in the address":   {Sources: ptr([]string{"https://user:secret@example.org"})},
		"user in the address":       {Sources: ptr([]string{"https://example.org@evil.example"})},
		"no host":                   {Sources: ptr([]string{"https:///path"})},
		"opaque":                    {Sources: ptr([]string{"https:example.org"})},
		"relative":                  {Sources: ptr([]string{"//example.org/a"})},
		"too many sources":          {Sources: ptr(many(maxSources + 1))},
		"source too long":           {Sources: ptr([]string{"https://example.org/" + strings.Repeat("a", maxSource)})},
		"machine without id":        {Machines: ptr([]MachineInput{{}})},
		"machine twice":             {Machines: ptr([]MachineInput{{HostID: "h"}, {HostID: "h"}})},
		"too many machines":         {Machines: ptr(make([]MachineInput, maxMachines+1))},
		"control in the version":    {Machines: ptr([]MachineInput{{HostID: "h", InstalledVersion: "1\r2"}})},
		"status reason over length": {StatusReason: ptr(strings.Repeat("a", maxStatusReason+1))},
	} {
		if err := in.clean(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCleanNormalizes(t *testing.T) {
	in := ItemInput{
		Identifiers: []string{" ghsa-88fg ", "GHSA-88FG", "cve-2026-1"},
		// Lengths are counted in characters, not in bytes.
		Product: ptr("  " + strings.Repeat("é", maxProduct) + " "),
		Action:  ptr("Update.\r\nThen <script>alert(1)</script> restart."),
		Sources: ptr([]string{"https://example.org/a?b=c#d"}),
	}
	if err := in.clean(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(in.Identifiers, []string{"GHSA-88FG", "CVE-2026-1"}) {
		t.Errorf("identifiers: %v", in.Identifiers)
	}
	if *in.Product != strings.Repeat("é", maxProduct) || *in.Action != "Update.\nThen <script>alert(1)</script> restart." {
		t.Errorf("texts: %q %q", *in.Product, *in.Action)
	}
	if got := productKey("  Proxmox   Backup Server "); got != "proxmox backup server" {
		t.Errorf("product key: %q", got)
	}
}
