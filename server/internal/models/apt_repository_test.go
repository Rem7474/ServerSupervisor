package models

import (
	"strings"
	"testing"
)

func TestAptRepositoryReportBounded(t *testing.T) {
	long := strings.Repeat("x", 5000)
	in := AptRepositoryReport{Problems: []AptRepositoryProblem{
		{ID: "not-an-id", Kind: AptKindNetwork},
		{ID: "0123456789abcdef", Kind: "something_else"},
		{ID: "0123456789abcdef", Kind: AptKindNotFound, Fix: "run_this",
			Repository: "https://user:secret@a.invalid/x", Message: "fetch https://u:p@a.invalid\n" + long,
			Changes: make([]AptRepositoryChange, 100), Files: []string{long}},
	}}
	out := in.Bounded()
	if len(out) != 1 {
		t.Fatalf("problems = %+v", out)
	}
	p := out[0]
	if p.Fix != "" || p.Repository != "https://a.invalid/x" || strings.Contains(p.Message, "u:p") ||
		strings.Contains(p.Message, "\n") || len(p.Message) > 500 || len(p.Changes) > 20 || len(p.Files[0]) > 300 {
		t.Errorf("problem = %+v", p)
	}
	if got := (AptRepositoryReport{}).Bounded(); got == nil || len(got) != 0 {
		t.Errorf("empty report = %#v, want an empty list", got)
	}
}
