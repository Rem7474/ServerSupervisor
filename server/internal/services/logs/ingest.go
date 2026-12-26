// Package logs is the application layer for centralized logs: it validates and
// rate-limits what agents upload, and builds safe LogsQL for what users read.
// Storage is behind logstore.Store; nothing here is persisted in Postgres.
package logs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/serversupervisor/server/internal/logstore"
	"golang.org/x/time/rate"
)

// Ingest outcomes the HTTP layer maps to 413 / 429 / 503 / 400.
var (
	ErrTooLarge    = errors.New("batch too large")
	ErrRateLimited = errors.New("host log rate exceeded")
	ErrBadBatch    = errors.New("no valid log line in batch")
)

// maxFieldBytes caps one field value so a single line can't dominate storage.
const maxFieldBytes = 16 * 1024

// Service ingests and queries logs.
type Service struct {
	store    logstore.Store
	maxBatch int
	rate     int

	mu       sync.Mutex
	limiters map[string]*rate.Limiter
	stats    map[string]*hostStats
	rejected map[string]int64 // reason -> count
}

type hostStats struct {
	Lines    int64
	LastSent time.Time
}

// NewService builds a Service. maxBatchBytes bounds an uncompressed upload and
// hostRate is the sustained lines/second one host may send.
func NewService(store logstore.Store, maxBatchBytes, hostRate int) *Service {
	return &Service{
		store: store, maxBatch: maxBatchBytes, rate: hostRate,
		limiters: map[string]*rate.Limiter{}, stats: map[string]*hostStats{}, rejected: map[string]int64{},
	}
}

// MaxBatchBytes is the uncompressed size limit the handler must enforce while
// reading the body.
func (s *Service) MaxBatchBytes() int { return s.maxBatch }

// Ingest validates an uncompressed NDJSON batch from one host, rewrites the
// identity fields to the authenticated host and forwards it to the store.
func (s *Service) Ingest(ctx context.Context, hostID, hostname string, body []byte, now time.Time) error {
	if len(body) > s.maxBatch {
		s.reject("too_large")
		return ErrTooLarge
	}
	out, n := sanitizeBatch(body, hostID, hostname, now)
	if n == 0 {
		s.reject("bad_batch")
		return ErrBadBatch
	}
	if !s.limiter(hostID).AllowN(now, n) {
		s.reject("rate_limited")
		return ErrRateLimited
	}
	if err := s.store.Insert(ctx, out); err != nil {
		s.reject("store_unavailable")
		return err
	}
	s.mu.Lock()
	st := s.stats[hostID]
	if st == nil {
		st = &hostStats{}
		s.stats[hostID] = st
	}
	st.Lines += int64(n)
	st.LastSent = now
	s.mu.Unlock()
	return nil
}

func (s *Service) limiter(hostID string) *rate.Limiter {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.limiters[hostID]
	if !ok {
		// Burst = 10 s of sustained rate so a 5 s agent batch always fits.
		l = rate.NewLimiter(rate.Limit(s.rate), s.rate*10)
		s.limiters[hostID] = l
	}
	return l
}

func (s *Service) reject(reason string) {
	s.mu.Lock()
	s.rejected[reason]++
	s.mu.Unlock()
}

// sanitizeBatch rewrites every line: identity is forced to the authenticated
// host (an agent can never write under another host's id), reserved "_" keys
// other than _time/_msg are dropped (no stream spoofing), values are bounded.
// Malformed lines are skipped; the count of kept lines is returned.
func sanitizeBatch(body []byte, hostID, hostname string, now time.Time) ([]byte, int) {
	var out bytes.Buffer
	kept := 0
	for _, line := range bytes.Split(body, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var raw map[string]any
		if err := json.Unmarshal(line, &raw); err != nil {
			continue
		}
		rec := make(map[string]string, len(raw)+2)
		for k, v := range raw {
			if len(k) > 128 || (len(k) > 0 && k[0] == '_' && k != "_time" && k != "_msg") {
				continue
			}
			switch x := v.(type) {
			case string:
				rec[k] = truncate(x)
			case float64, bool:
				b, _ := json.Marshal(x)
				rec[k] = string(b)
			}
		}
		if rec["_msg"] == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, rec["_time"]); err != nil || t.After(now.Add(5*time.Minute)) {
			rec["_time"] = now.UTC().Format(time.RFC3339Nano)
		}
		rec["host_id"] = hostID
		rec["hostname"] = hostname
		b, err := json.Marshal(rec)
		if err != nil {
			continue
		}
		out.Write(b)
		out.WriteByte('\n')
		kept++
	}
	return out.Bytes(), kept
}

func truncate(s string) string {
	if len(s) <= maxFieldBytes {
		return s
	}
	return s[:maxFieldBytes]
}

// HostIngestStat is the per-host row of the Settings → Logs panel.
type HostIngestStat struct {
	HostID   string    `json:"hostId"`
	Lines    int64     `json:"lines"`
	LastSent time.Time `json:"lastSent"`
}

// IngestStatus summarizes ingestion since the server started plus the store
// footprint.
type IngestStatus struct {
	Hosts    []HostIngestStat       `json:"hosts"`
	Rejected map[string]int64       `json:"rejected"`
	Storage  *logstore.StorageStats `json:"storage,omitempty"`
	Healthy  bool                   `json:"healthy"`
}

// Status returns in-process ingest counters and storage stats.
func (s *Service) Status(ctx context.Context) IngestStatus {
	s.mu.Lock()
	st := IngestStatus{Rejected: map[string]int64{}}
	for k, v := range s.rejected {
		st.Rejected[k] = v
	}
	for id, h := range s.stats {
		st.Hosts = append(st.Hosts, HostIngestStat{HostID: id, Lines: h.Lines, LastSent: h.LastSent})
	}
	s.mu.Unlock()
	if stats, err := s.store.Stats(ctx); err == nil {
		st.Storage = &stats
		st.Healthy = true
	}
	return st
}

// LastSent returns when a host last uploaded logs (zero if never since start).
func (s *Service) LastSent(hostID string) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h := s.stats[hostID]; h != nil {
		return h.LastSent
	}
	return time.Time{}
}
