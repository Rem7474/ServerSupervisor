package dispatch

import "testing"

func TestValidatePayload(t *testing.T) {
	cases := map[string]bool{
		``:                                    true,
		`{}`:                                  true,
		`{"env":{"SS_REPO_NAME":"a"}}`:        true,
		`{"working_dir":"/opt/x"}`:            true,
		`{"env":{"BASH_ENV":"$(id)"}}`:        false,
		`{"env":{"LD_PRELOAD":"/tmp/x.so"}}`:  false,
		`{"env":{"SS_OK":"1","PATH":"/tmp"}}`: false,
		`{"env":{"SS_A=B":"1"}}`:              false,
		`["not","an","object"]`:               false,
		`{broken`:                             false,
	}
	for payload, ok := range cases {
		if err := ValidatePayload(payload); (err == nil) != ok {
			t.Errorf("ValidatePayload(%s) = %v, want ok=%v", payload, err, ok)
		}
	}
}
