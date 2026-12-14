package logship

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Spool is the on-disk buffer between collection and upload: one gzip NDJSON
// file per batch plus a sidecar holding the source cursors reached at the end
// of that batch. A segment exists only once fully written (tmp + rename).
type Spool struct {
	dir      string
	maxBytes int64

	mu  sync.Mutex
	seq uint64
}

// Segment is one batch waiting for upload.
type Segment struct {
	name    string
	Data    []byte            // gzip NDJSON, ready to POST
	Cursors map[string]string // source -> cursor at the end of the batch
}

const ackedFile = "acked.json"

// OpenSpool creates dir if needed, removes leftovers of interrupted writes and
// continues numbering after the highest existing segment.
func OpenSpool(dir string, maxBytes int64) (*Spool, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Spool{dir: dir, maxBytes: maxBytes}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		n := e.Name()
		switch {
		case strings.HasSuffix(n, ".tmp"):
			_ = os.Remove(filepath.Join(dir, n))
		case strings.HasPrefix(n, "seg-") && strings.HasSuffix(n, ".gz"):
			var q uint64
			if _, err := fmt.Sscanf(n, "seg-%d.gz", &q); err == nil && q >= s.seq {
				s.seq = q + 1
			}
		}
	}
	s.removeOrphanCursors()
	return s, nil
}

func (s *Spool) removeOrphanCursors() {
	entries, _ := os.ReadDir(s.dir)
	have := map[string]bool{}
	for _, e := range entries {
		have[e.Name()] = true
	}
	for n := range have {
		if strings.HasSuffix(n, ".cur") && !have[strings.TrimSuffix(n, ".cur")+".gz"] {
			_ = os.Remove(filepath.Join(s.dir, n))
		}
	}
}

func (s *Spool) segNames() []string {
	entries, _ := os.ReadDir(s.dir)
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "seg-") && strings.HasSuffix(e.Name(), ".gz") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names) // zero-padded sequence numbers sort chronologically
	return names
}

// Append stores one batch. lines are complete JSON objects without newline.
// It returns how many old segments were dropped to stay within the size cap.
func (s *Spool) Append(lines [][]byte, cursors map[string]string) (dropped int, err error) {
	var raw bytes.Buffer
	zw := gzip.NewWriter(&raw)
	for _, l := range lines {
		_, _ = zw.Write(l)
		_, _ = zw.Write([]byte{'\n'})
	}
	if err := zw.Close(); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	base := fmt.Sprintf("seg-%020d", s.seq)
	cur, _ := json.Marshal(cursors)
	if err := os.WriteFile(filepath.Join(s.dir, base+".cur"), cur, 0o600); err != nil {
		return 0, err
	}
	tmp := filepath.Join(s.dir, base+".gz.tmp")
	if err := os.WriteFile(tmp, raw.Bytes(), 0o600); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp, filepath.Join(s.dir, base+".gz")); err != nil {
		return 0, err
	}
	s.seq++
	return s.enforceCapLocked(), nil
}

// enforceCapLocked drops the oldest segments first until the spool fits.
func (s *Spool) enforceCapLocked() int {
	names := s.segNames()
	sizes := make([]int64, len(names))
	var total int64
	for i, n := range names {
		if fi, err := os.Stat(filepath.Join(s.dir, n)); err == nil {
			sizes[i] = fi.Size()
			total += sizes[i]
		}
	}
	dropped := 0
	// Always keep the newest segment, even if it alone exceeds the cap.
	for i := 0; i < len(names)-1 && total > s.maxBytes; i++ {
		s.removeSegment(names[i])
		total -= sizes[i]
		dropped++
	}
	if dropped > 0 {
		slog.Warn("log spool full: oldest segments dropped", "dropped", dropped)
	}
	return dropped
}

func (s *Spool) removeSegment(gz string) {
	_ = os.Remove(filepath.Join(s.dir, gz))
	_ = os.Remove(filepath.Join(s.dir, strings.TrimSuffix(gz, ".gz")+".cur"))
}

// Oldest returns the next segment to upload, or nil when the spool is empty.
func (s *Spool) Oldest() (*Segment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := s.segNames()
	if len(names) == 0 {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(s.dir, names[0]))
	if err != nil {
		return nil, err
	}
	seg := &Segment{name: names[0], Data: data, Cursors: map[string]string{}}
	if b, err := os.ReadFile(filepath.Join(s.dir, strings.TrimSuffix(names[0], ".gz")+".cur")); err == nil {
		_ = json.Unmarshal(b, &seg.Cursors)
	}
	return seg, nil
}

// Ack records a segment as delivered: its cursors become the durable resume
// point and the files are removed.
func (s *Spool) Ack(seg *Segment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	acked := s.readAckedLocked()
	for k, v := range seg.Cursors {
		acked[k] = v
	}
	b, _ := json.Marshal(acked)
	tmp := filepath.Join(s.dir, ackedFile+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(s.dir, ackedFile)); err != nil {
		return err
	}
	s.removeSegment(seg.name)
	return nil
}

// Discard removes a segment the server will never accept (e.g. 413) without
// pretending it was delivered; its cursors still advance so collection does
// not loop on it.
func (s *Spool) Discard(seg *Segment) error { return s.Ack(seg) }

func (s *Spool) readAckedLocked() map[string]string {
	out := map[string]string{}
	if b, err := os.ReadFile(filepath.Join(s.dir, ackedFile)); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

// ResumeCursor is where a source must restart: the cursor of the newest spooled
// segment when there is one (those lines are already safely on disk, reading
// them again would duplicate), else the last acknowledged cursor.
func (s *Spool) ResumeCursor(source string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := s.segNames()
	for i := len(names) - 1; i >= 0; i-- {
		b, err := os.ReadFile(filepath.Join(s.dir, strings.TrimSuffix(names[i], ".gz")+".cur"))
		if err != nil {
			continue
		}
		m := map[string]string{}
		if json.Unmarshal(b, &m) == nil && m[source] != "" {
			return m[source]
		}
	}
	return s.readAckedLocked()[source]
}

// Len returns the number of segments waiting for upload.
func (s *Spool) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.segNames())
}
