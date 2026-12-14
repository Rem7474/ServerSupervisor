// Package logstore is the only place that knows the VictoriaLogs HTTP API.
// Everything else in the server talks to the Store interface, so the backend
// can be swapped or faked without touching callers.
package logstore

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ErrUnavailable is returned when the backend cannot be reached or answers 5xx.
var ErrUnavailable = errors.New("log store unavailable")

// Entry is one stored log line. Fields never contains _time, _msg or the
// internal _stream* keys.
type Entry struct {
	Time    time.Time         `json:"time"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields"`
}

// Bucket is one point of a hits histogram.
type Bucket struct {
	Time  time.Time `json:"time"`
	Count int64     `json:"count"`
}

// StorageStats describes the on-disk footprint of the store.
type StorageStats struct {
	DataBytes      int64 `json:"dataBytes"`
	FreeDiskBytes  int64 `json:"freeDiskBytes"`
	OldestUnixNano int64 `json:"-"`
}

// Store is what the rest of the server depends on.
type Store interface {
	Insert(ctx context.Context, ndjson []byte) error
	Query(ctx context.Context, query string, start, end time.Time, limit int) ([]Entry, error)
	Hits(ctx context.Context, query string, start, end time.Time, step time.Duration) ([]Bucket, error)
	// CountBy returns the number of lines matching query per value of field,
	// over the window [now-window, now].
	CountBy(ctx context.Context, query, field string, window time.Duration) (map[string]int64, error)
	Stats(ctx context.Context) (StorageStats, error)
	Health(ctx context.Context) error
}

// Client implements Store over HTTP.
type Client struct {
	base string
	http *http.Client
}

// New builds a client for a VictoriaLogs base URL (e.g. http://victorialogs:9428).
func New(baseURL string) *Client {
	return &Client{
		base: strings.TrimRight(baseURL, "/"),
		http: &http.Client{Timeout: 10 * time.Second},
	}
}

const streamFields = "host_id,unit"

// Insert sends newline-delimited JSON lines. Each line must carry _time, _msg,
// host_id; the caller is responsible for the identity fields.
func (c *Client) Insert(ctx context.Context, ndjson []byte) error {
	q := url.Values{"_stream_fields": {streamFields}, "_time_field": {"_time"}, "_msg_field": {"_msg"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/insert/jsonline?"+q.Encode(), bytes.NewReader(ndjson))
	if err != nil {
		return err
	}
	// Without this header VictoriaLogs answers 200 and silently drops the body.
	req.Header.Set("Content-Type", "application/x-ndjson")
	return c.do(req, nil)
}

func (c *Client) post(ctx context.Context, path string, form url.Values) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req, nil
}

func (c *Client) do(req *http.Request, out io.Writer) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		return fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("log store: status %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	if out != nil {
		_, err = io.Copy(out, resp.Body)
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

func rfc(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// Query runs a LogsQL query and returns up to limit entries, newest first.
func (c *Client) Query(ctx context.Context, query string, start, end time.Time, limit int) ([]Entry, error) {
	form := url.Values{"query": {query + " | sort by (_time desc)"}, "start": {rfc(start)}, "end": {rfc(end)}, "limit": {strconv.Itoa(limit)}}
	req, err := c.post(ctx, "/select/logsql/query", form)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := c.do(req, &buf); err != nil {
		return nil, err
	}
	var entries []Entry
	sc := bufio.NewScanner(&buf)
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var raw map[string]string
		if err := json.Unmarshal(line, &raw); err != nil {
			return nil, fmt.Errorf("log store: bad response line: %w", err)
		}
		e := Entry{Message: raw["_msg"], Fields: map[string]string{}}
		e.Time, _ = time.Parse(time.RFC3339Nano, raw["_time"])
		for k, v := range raw {
			if k == "_time" || k == "_msg" || strings.HasPrefix(k, "_stream") {
				continue
			}
			e.Fields[k] = v
		}
		entries = append(entries, e)
	}
	return entries, sc.Err()
}

// Hits returns a histogram of matching lines.
func (c *Client) Hits(ctx context.Context, query string, start, end time.Time, step time.Duration) ([]Bucket, error) {
	form := url.Values{"query": {query}, "start": {rfc(start)}, "end": {rfc(end)}, "step": {strconv.Itoa(int(step.Seconds())) + "s"}}
	req, err := c.post(ctx, "/select/logsql/hits", form)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := c.do(req, &buf); err != nil {
		return nil, err
	}
	var resp struct {
		Hits []struct {
			Timestamps []string `json:"timestamps"`
			Values     []int64  `json:"values"`
		} `json:"hits"`
	}
	if err := json.Unmarshal(buf.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("log store: bad hits response: %w", err)
	}
	var out []Bucket
	for _, h := range resp.Hits {
		for i, ts := range h.Timestamps {
			t, err := time.Parse(time.RFC3339Nano, ts)
			if err != nil || i >= len(h.Values) {
				continue
			}
			out = append(out, Bucket{Time: t, Count: h.Values[i]})
		}
	}
	return out, nil
}

// CountBy counts matching lines per value of field over the trailing window.
func (c *Client) CountBy(ctx context.Context, query, field string, window time.Duration) (map[string]int64, error) {
	q := fmt.Sprintf("%s _time:%ds | stats by (%s) count() as n", query, int(window.Seconds()), field)
	req, err := c.post(ctx, "/select/logsql/stats_query", url.Values{"query": {q}})
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := c.do(req, &buf); err != nil {
		return nil, err
	}
	var resp struct {
		Data struct {
			Result []struct {
				Metric map[string]string `json:"metric"`
				Value  []any             `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(buf.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("log store: bad stats response: %w", err)
	}
	out := map[string]int64{}
	for _, r := range resp.Data.Result {
		if len(r.Value) < 2 {
			continue
		}
		s, _ := r.Value[1].(string)
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			continue
		}
		out[r.Metric[field]] = n
	}
	return out, nil
}

// Stats reads the storage footprint from the Prometheus endpoint.
func (c *Client) Stats(ctx context.Context) (StorageStats, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/metrics", nil)
	if err != nil {
		return StorageStats{}, err
	}
	var buf bytes.Buffer
	if err := c.do(req, &buf); err != nil {
		return StorageStats{}, err
	}
	var st StorageStats
	sc := bufio.NewScanner(&buf)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "vl_data_size_bytes{"):
			st.DataBytes += promValue(line)
		case strings.HasPrefix(line, "vl_free_disk_space_bytes{"):
			st.FreeDiskBytes = promValue(line)
		}
	}
	return st, sc.Err()
}

func promValue(line string) int64 {
	i := strings.LastIndexByte(line, ' ')
	if i < 0 {
		return 0
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(line[i+1:]), 64)
	if err != nil {
		return 0
	}
	return int64(f)
}

// Health returns nil when the backend answers /health.
func (c *Client) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/health", nil)
	if err != nil {
		return err
	}
	return c.do(req, nil)
}

// Quote renders s as a LogsQL string literal (double-quoted, escaped), so user
// input can never terminate the literal or inject operators.
func Quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// InHosts builds a `host_id:in(...)` filter from a list of host ids.
func InHosts(ids []string) string {
	q := make([]string, len(ids))
	for i, id := range ids {
		q[i] = Quote(id)
	}
	return "host_id:in(" + strings.Join(q, ",") + ")"
}
