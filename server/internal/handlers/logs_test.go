package handlers

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/serversupervisor/server/internal/logstore"
	"github.com/serversupervisor/server/internal/models"
	logssvc "github.com/serversupervisor/server/internal/services/logs"
)

type stubLogStore struct {
	inserted []byte
	err      error
}

func (s *stubLogStore) Insert(_ context.Context, b []byte) error { s.inserted = b; return s.err }
func (s *stubLogStore) Query(context.Context, string, time.Time, time.Time, int) ([]logstore.Entry, error) {
	return nil, s.err
}
func (s *stubLogStore) Hits(context.Context, string, time.Time, time.Time, time.Duration) ([]logstore.Bucket, error) {
	return nil, s.err
}
func (s *stubLogStore) CountBy(context.Context, string, string, time.Duration) (map[string]int64, error) {
	return nil, s.err
}
func (s *stubLogStore) Stats(context.Context) (logstore.StorageStats, error) {
	return logstore.StorageStats{}, s.err
}
func (s *stubLogStore) Health(context.Context) error { return s.err }

func logsRouter(store *stubLogStore, maxBatch, rate int, role string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewLogsHandler(logssvc.NewService(store, maxBatch, rate), nil)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("host_id", "h1")
		c.Set("host", &models.Host{ID: "h1", Hostname: "srv-real"})
		c.Set("role", role)
	})
	r.POST("/api/agent/logs", h.ReceiveLogs)
	r.GET("/api/v1/hosts/:id/logs", h.HostLogs)
	r.GET("/api/v1/logs/search", h.SearchLogs)
	r.GET("/api/v1/logs/hits", h.LogHits)
	r.GET("/api/v1/logs/status", h.Status)
	return r
}

func postLogs(r *gin.Engine, body []byte, gz bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/agent/logs", bytes.NewReader(body))
	if gz {
		req.Header.Set("Content-Encoding", "gzip")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func gzipBytes(t *testing.T, s string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	if _, err := zw.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	_ = zw.Close()
	return b.Bytes()
}

func TestReceiveLogsGzipStoredUnderAuthenticatedHost(t *testing.T) {
	st := &stubLogStore{}
	r := logsRouter(st, 1<<20, 100, "admin")
	w := postLogs(r, gzipBytes(t, `{"_msg":"hello","host_id":"spoofed"}`+"\n"), true)
	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d", w.Code)
	}
	if !strings.Contains(string(st.inserted), `"host_id":"h1"`) || !strings.Contains(string(st.inserted), `"hostname":"srv-real"`) || strings.Contains(string(st.inserted), "spoofed") {
		t.Fatalf("identity not forced: %s", st.inserted)
	}
}

func TestReceiveLogsStatusCodes(t *testing.T) {
	line := `{"_msg":"a"}` + "\n"
	cases := []struct {
		name  string
		store *stubLogStore
		max   int
		rate  int
		body  []byte
		gz    bool
		want  int
		retry bool
	}{
		{"too large plain", &stubLogStore{}, 50, 100, []byte(strings.Repeat(line, 10)), false, http.StatusRequestEntityTooLarge, false},
		{"too large once decompressed", &stubLogStore{}, 50, 100, gzipBytes(t, strings.Repeat(line, 100)), true, http.StatusRequestEntityTooLarge, false},
		{"rate limited", &stubLogStore{}, 1 << 20, 1, []byte(strings.Repeat(line, 11)), false, http.StatusTooManyRequests, true},
		{"store down", &stubLogStore{err: logstore.ErrUnavailable}, 1 << 20, 100, []byte(line), false, http.StatusServiceUnavailable, true},
		{"nothing valid", &stubLogStore{}, 1 << 20, 100, []byte("garbage\n"), false, http.StatusBadRequest, false},
		{"corrupt gzip", &stubLogStore{}, 1 << 20, 100, []byte("not gzip"), true, http.StatusBadRequest, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := postLogs(logsRouter(tc.store, tc.max, tc.rate, "admin"), tc.body, tc.gz)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
			if tc.retry && w.Header().Get("Retry-After") == "" {
				t.Fatal("missing Retry-After")
			}
		})
	}
}

func TestHostLogsRawQueryIsAdminOnly(t *testing.T) {
	get := func(role string) int {
		r := logsRouter(&stubLogStore{}, 1<<20, 10, role)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/hosts/h1/logs?raw=error", nil))
		return w.Code
	}
	if got := get("operator"); got != http.StatusForbidden {
		t.Fatalf("operator raw = %d, want 403", got)
	}
	if got := get("admin"); got != http.StatusOK {
		t.Fatalf("admin raw = %d, want 200", got)
	}
}

func getLogs(r *gin.Engine, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	return w
}

func TestHostLogsRejectsMalformedParameters(t *testing.T) {
	r := logsRouter(&stubLogStore{}, 1<<20, 10, "admin")
	for _, q := range []string{"priority=high", "start=yesterday", "end=2026-13-45", "limit=many"} {
		if w := getLogs(r, "/api/v1/hosts/h1/logs?"+q); w.Code != http.StatusBadRequest {
			t.Errorf("%s -> %d, want 400", q, w.Code)
		}
	}
}

func TestSearchAndHitsReturnEmptyArraysNotNull(t *testing.T) {
	r := logsRouter(&stubLogStore{}, 1<<20, 10, "admin")
	for _, target := range []string{"/api/v1/hosts/h1/logs", "/api/v1/logs/search", "/api/v1/logs/hits?step=60"} {
		w := getLogs(r, target)
		if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "[]" {
			t.Errorf("%s -> %d %q, want 200 []", target, w.Code, w.Body.String())
		}
	}
}

func TestLogHitsRejectsInvalidStep(t *testing.T) {
	r := logsRouter(&stubLogStore{}, 1<<20, 10, "admin")
	for _, step := range []string{"0", "-5", "abc"} {
		if w := getLogs(r, "/api/v1/logs/hits?step="+step); w.Code != http.StatusBadRequest {
			t.Errorf("step=%s -> %d, want 400", step, w.Code)
		}
	}
}

func TestSearchSurfacesStoreOutage(t *testing.T) {
	r := logsRouter(&stubLogStore{err: logstore.ErrUnavailable}, 1<<20, 10, "admin")
	for _, target := range []string{"/api/v1/hosts/h1/logs", "/api/v1/logs/search", "/api/v1/logs/hits"} {
		if w := getLogs(r, target); w.Code != http.StatusBadGateway {
			t.Errorf("%s -> %d, want 502", target, w.Code)
		}
	}
}

func TestLogsStatusReportsStoreHealth(t *testing.T) {
	w := getLogs(logsRouter(&stubLogStore{}, 1<<20, 10, "admin"), "/api/v1/logs/status")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "healthy") {
		t.Fatalf("status = %d %s", w.Code, w.Body.String())
	}
}

// The agent discards its spool only on this exact signal, so it must be what a
// LOGS_ENABLED=false server answers.
func TestLogsDisabledAnswersExplicit404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/agent/logs", LogsDisabled)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/agent/logs", nil))
	if w.Code != http.StatusNotFound || w.Header().Get(LogsDisabledHeader) != "1" {
		t.Fatalf("code=%d header=%q", w.Code, w.Header().Get(LogsDisabledHeader))
	}
}
