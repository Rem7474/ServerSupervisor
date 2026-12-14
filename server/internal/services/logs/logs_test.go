package logs

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/logstore"
)

type fakeStore struct {
	inserted []byte
	query    string
	err      error
}

func (f *fakeStore) Insert(_ context.Context, b []byte) error { f.inserted = b; return f.err }
func (f *fakeStore) Query(_ context.Context, q string, _, _ time.Time, _ int) ([]logstore.Entry, error) {
	f.query = q
	return nil, f.err
}
func (f *fakeStore) Hits(_ context.Context, q string, _, _ time.Time, _ time.Duration) ([]logstore.Bucket, error) {
	f.query = q
	return nil, f.err
}
func (f *fakeStore) CountBy(context.Context, string, string, time.Duration) (map[string]int64, error) {
	return nil, f.err
}
func (f *fakeStore) Stats(context.Context) (logstore.StorageStats, error) {
	return logstore.StorageStats{DataBytes: 1}, f.err
}
func (f *fakeStore) Health(context.Context) error { return f.err }

func TestIngestOverwritesIdentityAndDropsReservedKeys(t *testing.T) {
	st := &fakeStore{}
	s := NewService(st, 1<<20, 100)
	now := time.Now()
	body := `{"_msg":"hi","host_id":"victim","hostname":"evil","_stream":"{x=1}","_stream_id":"1","unit":"ssh"}` + "\n" + "garbage\n" + `{"no":"msg"}` + "\n"
	if err := s.Ingest(context.Background(), "h1", "srv", []byte(body), now); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(st.inserted)), "\n")
	if len(lines) != 1 {
		t.Fatalf("kept %d lines, want 1 (malformed and msg-less dropped)", len(lines))
	}
	var rec map[string]string
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatal(err)
	}
	if rec["host_id"] != "h1" || rec["hostname"] != "srv" {
		t.Fatalf("identity not overwritten: %v", rec)
	}
	if _, ok := rec["_stream"]; ok {
		t.Fatalf("reserved key kept: %v", rec)
	}
	if rec["_time"] == "" || rec["unit"] != "ssh" {
		t.Fatalf("rec = %v", rec)
	}
}

func TestIngestLimits(t *testing.T) {
	st := &fakeStore{}
	s := NewService(st, 100, 1) // burst 10 lines
	now := time.Now()
	if err := s.Ingest(context.Background(), "h1", "n", []byte(strings.Repeat("x", 101)), now); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
	if err := s.Ingest(context.Background(), "h1", "n", []byte("nope\n"), now); !errors.Is(err, ErrBadBatch) {
		t.Fatalf("want ErrBadBatch, got %v", err)
	}
	s2 := NewService(st, 1<<20, 1)
	big := strings.Repeat(`{"_msg":"a"}`+"\n", 11)
	if err := s2.Ingest(context.Background(), "h1", "n", []byte(big), now); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("want ErrRateLimited, got %v", err)
	}
	// Another host has its own bucket.
	if err := s2.Ingest(context.Background(), "h2", "n", []byte(`{"_msg":"a"}`+"\n"), now); err != nil {
		t.Fatalf("other host throttled: %v", err)
	}
	// A store outage is surfaced so the agent keeps its cursor.
	st.err = logstore.ErrUnavailable
	if err := s2.Ingest(context.Background(), "h3", "n", []byte(`{"_msg":"a"}`+"\n"), now); !errors.Is(err, logstore.ErrUnavailable) {
		t.Fatalf("want ErrUnavailable, got %v", err)
	}
	if got := s2.Status(context.Background()).Rejected["rate_limited"]; got != 1 {
		t.Fatalf("rejected counter = %d", got)
	}
}

func TestBuildQueryAlwaysScopesHosts(t *testing.T) {
	p := 4
	q, err := BuildQuery(SearchParams{HostIDs: []string{"h1"}, Text: `x" OR host_id:*`, Unit: `ssh"`, MaxPriority: &p, Raw: "error"})
	if err != nil {
		t.Fatal(err)
	}
	want := `host_id:in("h1") AND unit:="ssh\"" AND priority:range[0, 4] AND "x\" OR host_id:*" AND (error)`
	if q != want {
		t.Fatalf("query =\n%s\nwant\n%s", q, want)
	}
	if _, err := BuildQuery(SearchParams{HostIDs: []string{}}); err == nil {
		t.Fatal("empty scope must match nothing, not everything")
	}
	bad := 9
	if _, err := BuildQuery(SearchParams{HostIDs: []string{"h"}, MaxPriority: &bad}); err == nil {
		t.Fatal("priority 9 accepted")
	}
}

func TestSearchWindowAndErrors(t *testing.T) {
	st := &fakeStore{}
	s := NewService(st, 1<<20, 10)
	now := time.Now()
	_, err := s.Search(context.Background(), SearchParams{HostIDs: []string{"h"}, Start: now.Add(-8 * 24 * time.Hour), End: now})
	if err == nil {
		t.Fatal("8-day window accepted without raw")
	}
	if _, err := s.Search(context.Background(), SearchParams{HostIDs: []string{"h"}, Raw: "x", Start: now.Add(-8 * 24 * time.Hour), End: now}); err != nil {
		t.Fatalf("admin raw window rejected: %v", err)
	}
	st.err = logstore.ErrUnavailable
	if _, err := s.Search(context.Background(), SearchParams{HostIDs: []string{"h"}}); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("store outage not surfaced: %v", err)
	}
}
