package logstore_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/logstore"
	"github.com/serversupervisor/server/internal/testutil"
)

func TestQuoteNeutralisesInjection(t *testing.T) {
	got := logstore.Quote(`a" OR host_id:* | delete`)
	if got != `"a\" OR host_id:* | delete"` {
		t.Fatalf("quote = %s", got)
	}
	if f := logstore.InHosts([]string{"h1", `h"2`}); f != `host_id:in("h1","h\"2")` {
		t.Fatalf("in = %s", f)
	}
}

func TestInsertSendsNDJSONContentType(t *testing.T) {
	var ct, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ct, path = r.Header.Get("Content-Type"), r.URL.RawQuery
		w.WriteHeader(200)
	}))
	defer srv.Close()
	if err := logstore.New(srv.URL).Insert(context.Background(), []byte("{}\n")); err != nil {
		t.Fatal(err)
	}
	if ct != "application/x-ndjson" {
		t.Fatalf("content-type = %q (VictoriaLogs silently drops other types)", ct)
	}
	if !strings.Contains(path, "_stream_fields=host_id%2Cunit") {
		t.Fatalf("query = %s", path)
	}
}

func TestServerErrorIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer srv.Close()
	if err := logstore.New(srv.URL).Insert(context.Background(), []byte("{}\n")); !errors.Is(err, logstore.ErrUnavailable) {
		t.Fatalf("want ErrUnavailable, got %v", err)
	}
	if err := logstore.New("http://127.0.0.1:1").Health(context.Background()); !errors.Is(err, logstore.ErrUnavailable) {
		t.Fatalf("unreachable: want ErrUnavailable, got %v", err)
	}
}

func TestVictoriaLogsRoundTrip(t *testing.T) {
	c := logstore.New(testutil.NewVictoriaLogs(t))
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	line := func(host, msg, prio string) string {
		return fmt.Sprintf(`{"_time":%q,"_msg":%q,"host_id":%q,"unit":"ssh.service","priority":%q}`, now.Format(time.RFC3339), msg, host, prio)
	}
	body := strings.Join([]string{line("h1", "Failed password for root", "4"), line("h1", "ok", "6"), line("h2", "other host", "4")}, "\n") + "\n"
	if err := c.Insert(ctx, []byte(body)); err != nil {
		t.Fatal(err)
	}
	var entries []logstore.Entry
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		var err error
		entries, err = c.Query(ctx, logstore.InHosts([]string{"h1"})+" AND priority:range[0, 4]", now.Add(-time.Hour), now.Add(time.Hour), 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) > 0 {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if len(entries) != 1 || entries[0].Message != "Failed password for root" || entries[0].Fields["host_id"] != "h1" {
		t.Fatalf("entries = %+v", entries)
	}
	if _, leaked := entries[0].Fields["_stream"]; leaked {
		t.Fatal("internal _stream field leaked")
	}
	// A quoted hostile value matches nothing instead of widening the query.
	hostile, err := c.Query(ctx, logstore.InHosts([]string{`h1" OR host_id:"h2`}), now.Add(-time.Hour), now.Add(time.Hour), 10)
	if err != nil || len(hostile) != 0 {
		t.Fatalf("injection leaked rows: %v %+v", err, hostile)
	}
	counts, err := c.CountBy(ctx, "*", "host_id", time.Hour)
	if err != nil || counts["h1"] != 2 || counts["h2"] != 1 {
		t.Fatalf("counts = %v err=%v", counts, err)
	}
	hits, err := c.Hits(ctx, "*", now.Add(-time.Hour), now.Add(time.Hour), time.Hour)
	var total int64
	for _, b := range hits {
		total += b.Count
	}
	if err != nil || total != 3 {
		t.Fatalf("hits total = %d err=%v", total, err)
	}
	st, err := c.Stats(ctx)
	if err != nil || st.DataBytes <= 0 {
		t.Fatalf("stats = %+v err=%v", st, err)
	}
}
