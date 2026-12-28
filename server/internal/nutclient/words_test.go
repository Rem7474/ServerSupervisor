package nutclient

import (
	"slices"
	"testing"
)

// A password may hold any of these; a line it could cut short would send something else.
func TestQuoteSurvivesSplit(t *testing.T) {
	for _, v := range []string{"", "plain", "two words", `a "b\`, `\"`, "é #1=2"} {
		got, err := split("PASSWORD " + quote(v))
		if err != nil || !slices.Equal(got, []string{"PASSWORD", v}) {
			t.Errorf("%q became %q (%v)", v, got, err)
		}
	}
}
