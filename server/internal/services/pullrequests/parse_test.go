package pullrequests

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type sample struct{ Title, Branch, Body, Commit string }

// readSample reads a pull request taken from a public repository.
func readSample(t *testing.T, name string) sample {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var s sample
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func find(updates []Update, name string) (Update, bool) {
	for _, u := range updates {
		if u.Package == name {
			return u, true
		}
	}
	return Update{}, false
}

func TestParseRealPullRequests(t *testing.T) {
	for _, tc := range []struct {
		sample string
		count  int
		want   []Update
	}{
		// A single update: the dot ending the sentence is not in the version.
		{"OpenCharge-40", 1, []Update{{"go", "github.com/go-chi/chi/v5", "5.3.1", "5.5.0", "production"}}},
		{"AutoLedger-1171", 1, []Update{{"go", "github.com/jackc/pgx/v5", "5.13.0", "5.14.0", "production"}}},
		{"ICSExplorer-91", 1, []Update{{"actions", "golangci/golangci-lint-action", "9.3.0", "10.0.0", "production"}}},
		{"PresenceEsisar-25", 5, []Update{
			{"npm", "multer", "2.4.0", "2.5.0", "production"},
			{"npm", "nodemailer", "10.0.16", "10.6.6", "production"},
		}},
		// Cut by GitHub at 64 KB, with duplicated rows in its table.
		{"CarsTCO-34", 13, []Update{
			{"npm", "vite", "8.1.5", "8.3.6", "development"},
			{"npm", "@types/react", "19.2.17", "19.3.0", "development"},
			{"npm", "react", "19.2.8", "19.3.1", "production"},
		}},
	} {
		t.Run(tc.sample, func(t *testing.T) {
			s := readSample(t, tc.sample)
			got, complete := ParseUpdates(s.Branch, s.Title, s.Body, s.Commit)
			if !complete || len(got) != tc.count {
				t.Fatalf("complete=%v, %d updates, want %d: %+v", complete, len(got), tc.count, got)
			}
			for _, w := range tc.want {
				if u, _ := find(got, w.Package); u != w {
					t.Errorf("got %+v, want %+v", u, w)
				}
			}
		})
	}
}

func TestParseIncompleteAndUnreadable(t *testing.T) {
	s := readSample(t, "CarsTCO-34")

	// Cut in the middle of the table, without the commit: fewer than announced.
	cut := s.Body[:strings.Index(s.Body, "| [recharts]")]
	got, complete := ParseUpdates(s.Branch, s.Title, cut, "")
	if complete || len(got) != 4 {
		t.Errorf("cut table: complete=%v, %d updates", complete, len(got))
	}

	// Nothing readable.
	got, complete = ParseUpdates("dependabot/npm_and_yarn/x-1", "Security update", "See the notes.", "")
	if complete || len(got) != 0 {
		t.Errorf("unreadable: complete=%v %+v", complete, got)
	}

	// Release notes quote other updates, here in a section cut before its end.
	body := "Bumps [a](https://example.com) from 1.0 to 1.1 in /web.\n<details>\n<details>\n</details>\nBumps b from 2 to 3.\n"
	got, complete = ParseUpdates("dependabot-npm_and_yarn-web-a-1.1", "Bump a from 1.0 to 1.1", body, "")
	want := Update{"npm", "a", "1.0", "1.1", "unknown"}
	if !complete || len(got) != 1 || got[0] != want {
		t.Errorf("folded notes: complete=%v %+v", complete, got)
	}

	// Without a text, the title is left.
	got, _ = ParseUpdates("dependabot/docker/golang-1.22", "build: bump golang from 1.21 to 1.22 in /server", "", "")
	want = Update{"docker", "golang", "1.21", "1.22", "unknown"}
	if len(got) != 1 || got[0] != want {
		t.Errorf("title only: %+v", got)
	}
}
