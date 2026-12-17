package sender

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/serversupervisor/agent/internal/config"
)

func TestPostLogsSendsGzipNDJSONWithAPIKeyAndParsesRetryAfter(t *testing.T) {
	var gotType, gotEncoding, gotKey, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotType, gotEncoding, gotKey, gotPath = r.Header.Get("Content-Type"), r.Header.Get("Content-Encoding"), r.Header.Get("X-API-Key"), r.URL.Path
		w.Header().Set("Retry-After", "45")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	s := New(&config.Config{ServerURL: srv.URL, APIKey: "k"})
	res, err := s.PostLogs(context.Background(), []byte("gz"))
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/agent/logs" || gotType != "application/x-ndjson" || gotEncoding != "gzip" || gotKey != "k" {
		t.Errorf("request = %s %q %q %q", gotPath, gotType, gotEncoding, gotKey)
	}
	if res.Status != http.StatusTooManyRequests || res.RetryAfter != 45*time.Second {
		t.Errorf("result = %+v", res)
	}
}

func TestPostLogsIgnoresAbsurdRetryAfterAndReportsTransportErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "999999")
		w.WriteHeader(http.StatusNoContent)
	}))
	s := New(&config.Config{ServerURL: srv.URL})
	res, err := s.PostLogs(context.Background(), nil)
	if err != nil || res.Status != http.StatusNoContent || res.RetryAfter != 0 {
		t.Fatalf("res=%+v err=%v: an out-of-range Retry-After must be dropped", res, err)
	}
	srv.Close()
	if _, err := s.PostLogs(context.Background(), nil); err == nil {
		t.Fatal("a refused connection must surface as an error, not a status")
	}
}

func TestPostLogsFlagsOnlyAnExplicitLogsDisabled404(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header string
		want   bool
	}{
		{"explicit signal", "1", true},
		{"bare 404 from a proxy or an older server", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.header != "" {
					w.Header().Set("X-Logs-Disabled", tc.header)
				}
				w.WriteHeader(http.StatusNotFound)
			}))
			defer srv.Close()
			res, err := New(&config.Config{ServerURL: srv.URL}).PostLogs(context.Background(), nil)
			if err != nil || res.Status != http.StatusNotFound || res.LogsDisabled != tc.want {
				t.Fatalf("res=%+v err=%v, want LogsDisabled=%v", res, err, tc.want)
			}
		})
	}
}
