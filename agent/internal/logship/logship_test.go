package logship

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMaskRedactsSecretsButKeepsSecurityLines(t *testing.T) {
	cases := map[string]string{
		"Authorization: Bearer abc.def.ghi":                          "Authorization: Bearer ***",
		"connecting with password=hunter2 to db":                     "connecting with password=*** to db",
		`{"api_key": "sk-123456"}`:                                   `{"api_key": "***"}`,
		"pull https://bob:" + "s3cret" + "@registry.example.com/x":   "pull https://bob:***@registry.example.com/x",
		"key ssk_abcd1234_SECRETSECRET used":                         "key ssk_*** used",
		"aws AKIAABCDEFGHIJKLMNOP":                                   "aws AKIA***",
		"token ghp_abcdefghijklmnopqrstuvwxyz0123456789":             "token gh*_***",
		"jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abcde": "jwt jwt.***",
		// Security-relevant lines must survive untouched.
		"Failed password for invalid user admin from 10.0.0.9 port 22 ssh2":   "Failed password for invalid user admin from 10.0.0.9 port 22 ssh2",
		"Accepted publickey for root from 10.0.0.9 port 5222 ssh2":            "Accepted publickey for root from 10.0.0.9 port 5222 ssh2",
		"sudo: bob : TTY=pts/0 ; PWD=/home/bob ; USER=root ; COMMAND=/bin/ls": "sudo: bob : TTY=pts/0 ; PWD=/home/bob ; USER=root ; COMMAND=/bin/ls",
	}
	for in, want := range cases {
		if got := Mask(in); got != want {
			t.Errorf("Mask(%q)\n got  %q\n want %q", in, got, want)
		}
	}
}

func readSeg(t *testing.T, seg *Segment) []string {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(seg.Data))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(zr)
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestSpoolRoundTripAndResumeCursor(t *testing.T) {
	dir := t.TempDir()
	sp, err := OpenSpool(dir, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sp.Append([][]byte{[]byte(`{"a":1}`), []byte(`{"a":2}`)}, map[string]string{"journald": "c1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sp.Append([][]byte{[]byte(`{"a":3}`)}, map[string]string{"journald": "c2"}); err != nil {
		t.Fatal(err)
	}
	// Nothing acked yet, but both segments are on disk: resume after the newest
	// so a restart does not duplicate lines already spooled.
	if got := sp.ResumeCursor("journald"); got != "c2" {
		t.Fatalf("resume = %q, want c2", got)
	}
	seg, _ := sp.Oldest()
	if l := readSeg(t, seg); len(l) != 2 || l[0] != `{"a":1}` {
		t.Fatalf("oldest = %v", l)
	}
	if err := sp.Ack(seg); err != nil {
		t.Fatal(err)
	}
	// Crash after the ack: a fresh process sees the remaining segment and the
	// acked cursor.
	sp2, err := OpenSpool(dir, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if sp2.Len() != 1 || sp2.ResumeCursor("journald") != "c2" {
		t.Fatalf("len=%d resume=%q", sp2.Len(), sp2.ResumeCursor("journald"))
	}
	next, _ := sp2.Oldest()
	if err := sp2.Ack(next); err != nil {
		t.Fatal(err)
	}
	if sp2.Len() != 0 || sp2.ResumeCursor("journald") != "c2" {
		t.Fatalf("after full ack: len=%d resume=%q", sp2.Len(), sp2.ResumeCursor("journald"))
	}
}

func TestSpoolDropsOldestFirstWhenFull(t *testing.T) {
	sp, err := OpenSpool(t.TempDir(), 600)
	if err != nil {
		t.Fatal(err)
	}
	noise := func(i int) [][]byte {
		var b bytes.Buffer
		for k := 0; k < 40; k++ { // incompressible-ish
			b.WriteString(time.Now().Format(time.RFC3339Nano))
			b.WriteString(string(rune('a' + (i*7+k)%26)))
		}
		return [][]byte{[]byte(`{"n":"` + b.String() + `"}`)}
	}
	total := 0
	for i := 0; i < 8; i++ {
		d, err := sp.Append(noise(i), map[string]string{"journald": string(rune('0' + i))})
		if err != nil {
			t.Fatal(err)
		}
		total += d
	}
	if total == 0 || sp.Len() >= 8 {
		t.Fatalf("nothing dropped: dropped=%d len=%d", total, sp.Len())
	}
	// The newest data survives; the oldest is what went.
	if got := sp.ResumeCursor("journald"); got != "7" {
		t.Fatalf("newest cursor = %q, want 7", got)
	}
	first, _ := sp.Oldest()
	if first.Cursors["journald"] == "0" {
		t.Fatal("oldest segment was kept while newer ones were dropped")
	}
}

func TestSpoolIgnoresInterruptedWrite(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "seg-00000000000000000007.gz.tmp"), []byte("half"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "seg-00000000000000000007.cur"), []byte(`{"journald":"lost"}`), 0o600)
	sp, err := OpenSpool(dir, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if sp.Len() != 0 || sp.ResumeCursor("journald") != "" {
		t.Fatalf("partial segment leaked: len=%d resume=%q", sp.Len(), sp.ResumeCursor("journald"))
	}
}

// goldenJournal are real `journalctl -o json` shapes from sshd/sudo/docker on
// Debian 12 and Ubuntu 24.04 (trimmed to the fields the agent reads).
var goldenJournal = []string{
	`{"__CURSOR":"s=1;i=1","__REALTIME_TIMESTAMP":"1765700000000000","PRIORITY":"6","SYSLOG_IDENTIFIER":"sshd","_SYSTEMD_UNIT":"ssh.service","_PID":"811","_COMM":"sshd","_UID":"0","_TRANSPORT":"syslog","MESSAGE":"Accepted publickey for root from 10.0.0.9 port 51234 ssh2: ED25519 SHA256:abc"}`,
	`{"__CURSOR":"s=1;i=2","__REALTIME_TIMESTAMP":"1765700001000000","PRIORITY":"5","SYSLOG_IDENTIFIER":"sudo","_COMM":"sudo","_TRANSPORT":"syslog","MESSAGE":"bob : TTY=pts/0 ; PWD=/home/bob ; USER=root ; COMMAND=/usr/bin/apt update"}`,
	`{"__CURSOR":"s=1;i=3","__REALTIME_TIMESTAMP":"1765700002000000","PRIORITY":"7","_SYSTEMD_UNIT":"chatty.service","MESSAGE":"debug noise"}`,
	`{"__CURSOR":"s=1;i=4","__REALTIME_TIMESTAMP":"1765700003000000","PRIORITY":"6","_SYSTEMD_UNIT":"docker-abc.scope","MESSAGE":"token=SECRET123 refreshed"}`,
	`{"__CURSOR":"s=1;i=5","__REALTIME_TIMESTAMP":"1765700004000000","PRIORITY":"6","_SYSTEMD_UNIT":"binary.service","MESSAGE":[104,105,255]}`,
}

func TestJournaldConvertGolden(t *testing.T) {
	j := NewJournald(JournalOptions{MinPriority: 6, ExcludeUnits: []string{"docker-*.scope"}})
	l, cur, ok := j.convert([]byte(goldenJournal[0]))
	if !ok || cur != "s=1;i=1" {
		t.Fatalf("ssh line: ok=%v cur=%q", ok, cur)
	}
	var rec map[string]string
	_ = json.Unmarshal(l.JSON, &rec)
	if rec["unit"] != "ssh.service" || rec["priority"] != "6" || rec["source"] != "journald" || rec["pid"] != "811" ||
		!strings.HasPrefix(rec["_msg"], "Accepted publickey for root") || rec["_time"] != "2025-12-14T08:13:20Z" {
		t.Fatalf("rec = %v", rec)
	}
	// sudo has no unit: falls back to the syslog identifier.
	l, _, ok = j.convert([]byte(goldenJournal[1]))
	_ = json.Unmarshal(l.JSON, &rec)
	if !ok || rec["unit"] != "sudo" {
		t.Fatalf("sudo unit = %q ok=%v", rec["unit"], ok)
	}
	// Debug is above MinPriority: dropped, but the cursor still advances.
	if _, cur, ok = j.convert([]byte(goldenJournal[2])); ok || cur != "s=1;i=3" {
		t.Fatalf("debug: ok=%v cur=%q", ok, cur)
	}
	// Excluded unit glob.
	if _, _, ok = j.convert([]byte(goldenJournal[3])); ok {
		t.Fatal("excluded unit shipped")
	}
	// Binary MESSAGE is decoded and made valid UTF-8.
	l, _, ok = j.convert([]byte(goldenJournal[4]))
	_ = json.Unmarshal(l.JSON, &rec)
	if !ok || !strings.HasPrefix(rec["_msg"], "hi") {
		t.Fatalf("binary message: ok=%v msg=%q", ok, rec["_msg"])
	}
	// Secrets are masked before leaving the process.
	j2 := NewJournald(JournalOptions{MinPriority: 7})
	l, _, _ = j2.convert([]byte(goldenJournal[3]))
	if strings.Contains(string(l.JSON), "SECRET123") {
		t.Fatalf("secret leaked: %s", l.JSON)
	}
}

func TestJournaldSupervisesAndResumesAfterCursor(t *testing.T) {
	dir := t.TempDir()
	counter := filepath.Join(dir, "calls")
	argsLog := filepath.Join(dir, "args")
	script := filepath.Join(dir, "journalctl")
	// First run emits one line then dies; the second must be started with
	// --after-cursor of that line, and emits another.
	body := `#!/bin/sh
echo "$@" >> ` + argsLog + `
n=$(cat ` + counter + ` 2>/dev/null || echo 0)
n=$((n+1)); echo $n > ` + counter + `
if [ "$n" = 1 ]; then
  echo '{"__CURSOR":"c1","__REALTIME_TIMESTAMP":"1765700000000000","PRIORITY":"6","_SYSTEMD_UNIT":"a.service","MESSAGE":"first"}'
  exit 1
fi
echo '{"__CURSOR":"c2","__REALTIME_TIMESTAMP":"1765700001000000","PRIORITY":"6","_SYSTEMD_UNIT":"a.service","MESSAGE":"second"}'
exec sleep 30
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out := make(chan Line, 8)
	go NewJournald(JournalOptions{MinPriority: 6, Bin: script}).Run(ctx, "", out)
	var got []Line
	for len(got) < 2 {
		select {
		case l := <-out:
			got = append(got, l)
		case <-ctx.Done():
			t.Fatalf("timeout, got %d lines", len(got))
		}
	}
	cancel()
	args, _ := os.ReadFile(argsLog)
	lines := strings.Split(strings.TrimSpace(string(args)), "\n")
	if got[0].Cursor != "c1" || got[1].Cursor != "c2" {
		t.Fatalf("cursors = %q %q", got[0].Cursor, got[1].Cursor)
	}
	if !strings.Contains(lines[0], "-n 0") || !strings.Contains(lines[1], "--after-cursor=c1") {
		t.Fatalf("journalctl args: %v", lines)
	}
}

type fakePoster struct {
	mu      sync.Mutex
	results []PostResult
	err     error
	calls   int
}

func (f *fakePoster) PostLogs(context.Context, []byte) (PostResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.err != nil {
		return PostResult{}, f.err
	}
	r := f.results[0]
	if len(f.results) > 1 {
		f.results = f.results[1:]
	}
	return r, nil
}

func (f *fakePoster) n() int { f.mu.Lock(); defer f.mu.Unlock(); return f.calls }

func runUpload(t *testing.T, sh *Shipper, until func() bool) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { sh.Upload(ctx); close(done) }()
	deadline := time.Now().Add(10 * time.Second)
	for !until() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	if !until() {
		t.Fatal("condition not reached")
	}
}

func TestUploadAdvancesCursorOnlyOnAck(t *testing.T) {
	sp, _ := OpenSpool(t.TempDir(), 1<<20)
	_, _ = sp.Append([][]byte{[]byte(`{"_msg":"x"}`)}, map[string]string{"journald": "c9"})
	// 503 then 204: the segment must survive the failure and the acked cursor
	// must stay empty until the 204.
	p := &fakePoster{results: []PostResult{{Status: 503, RetryAfter: 50 * time.Millisecond}, {Status: 204}}}
	sh := &Shipper{Spool: sp, Poster: p}
	runUpload(t, sh, func() bool { return p.n() >= 2 && sp.Len() == 0 })
	sp2, _ := OpenSpool(sp.dir, 1<<20)
	if sp2.ResumeCursor("journald") != "c9" {
		t.Fatalf("acked cursor = %q", sp2.ResumeCursor("journald"))
	}
}

func TestUploadKeepsSegmentOnTransportErrorAnd429(t *testing.T) {
	sp, _ := OpenSpool(t.TempDir(), 1<<20)
	_, _ = sp.Append([][]byte{[]byte(`{"_msg":"x"}`)}, map[string]string{"journald": "c1"})
	p := &fakePoster{err: io.ErrUnexpectedEOF}
	sh := &Shipper{Spool: sp, Poster: p}
	runUpload(t, sh, func() bool { return p.n() >= 1 })
	if sp.Len() != 1 || sp.ResumeCursor("journald") != "c1" {
		t.Fatalf("segment lost on transport error: len=%d", sp.Len())
	}
	p2 := &fakePoster{results: []PostResult{{Status: 429, RetryAfter: time.Hour}}}
	sh2 := &Shipper{Spool: sp, Poster: p2}
	runUpload(t, sh2, func() bool { return p2.n() >= 1 })
	if sp.Len() != 1 {
		t.Fatal("segment lost on 429")
	}
}

func TestUploadDropsRejectedAndPausesOn404(t *testing.T) {
	sp, _ := OpenSpool(t.TempDir(), 1<<20)
	_, _ = sp.Append([][]byte{[]byte(`{"_msg":"x"}`)}, nil)
	p := &fakePoster{results: []PostResult{{Status: 413}}}
	runUpload(t, &Shipper{Spool: sp, Poster: p}, func() bool { return sp.Len() == 0 })

	_, _ = sp.Append([][]byte{[]byte(`{"_msg":"y"}`)}, nil)
	p404 := &fakePoster{results: []PostResult{{Status: 404, LogsDisabled: true}}}
	runUpload(t, &Shipper{Spool: sp, Poster: p404, DisabledPause: time.Hour}, func() bool { return p404.n() >= 1 })
	time.Sleep(100 * time.Millisecond)
	if p404.n() != 1 || sp.Len() != 0 {
		t.Fatalf("an explicit logs-disabled 404 must pause without hammering and empty the spool: calls=%d len=%d", p404.n(), sp.Len())
	}
}

// A 404 without the logs-disabled signal (reverse proxy misroute, server
// version without the route) must not destroy buffered lines: they may be the
// only copy of security logs written during an outage.
func TestUploadKeepsSpoolOnBare404(t *testing.T) {
	sp, _ := OpenSpool(t.TempDir(), 1<<20)
	_, _ = sp.Append([][]byte{[]byte(`{"_msg":"x"}`)}, nil)
	p := &fakePoster{results: []PostResult{{Status: 404}}}
	sh := &Shipper{Spool: sp, Poster: p, DisabledPause: time.Hour}
	runUpload(t, sh, func() bool { return p.n() >= 1 })
	time.Sleep(100 * time.Millisecond)
	if p.n() != 1 || sp.Len() != 1 || sh.disabled() {
		t.Fatalf("bare 404 must pause uploads but keep the spool and keep collecting: calls=%d len=%d disabled=%v", p.n(), sp.Len(), sh.disabled())
	}
}

// With logs disabled on the server, new lines must not be written to disk at
// all during the pause (the spool would otherwise fill to its cap on every host).
func TestBatchDropsLinesWhileServerHasLogsDisabled(t *testing.T) {
	sp, _ := OpenSpool(t.TempDir(), 1<<20)
	_, _ = sp.Append([][]byte{[]byte(`{"_msg":"x"}`)}, nil)
	sh := &Shipper{Spool: sp, Poster: &fakePoster{results: []PostResult{{Status: 404, LogsDisabled: true}}}, DisabledPause: time.Hour, FlushEvery: 10 * time.Millisecond}
	runUpload(t, sh, func() bool { return sh.disabled() })

	in := make(chan Line, 4)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { sh.Batch(ctx, in); close(done) }()
	in <- Line{JSON: []byte(`{"_msg":"y"}`), Source: "docker:a", Cursor: "c1"}
	time.Sleep(100 * time.Millisecond)
	cancel()
	<-done
	if sp.Len() != 0 {
		t.Fatalf("lines were spooled while the server has logs disabled: len=%d", sp.Len())
	}
}

func TestBatchFlushesOnSizeAndShutdown(t *testing.T) {
	sp, _ := OpenSpool(t.TempDir(), 1<<20)
	sh := &Shipper{Spool: sp, FlushEvery: time.Hour, FlushBytes: 30}
	in := make(chan Line, 8)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { sh.Batch(ctx, in); close(done) }()
	for i, c := range []string{"c1", "c2", "c3"} {
		in <- Line{JSON: []byte(`{"_msg":"0123456789012345"}`), Source: "journald", Cursor: c}
		_ = i
	}
	deadline := time.Now().Add(5 * time.Second)
	for sp.Len() < 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if sp.Len() < 1 {
		t.Fatal("no segment written")
	}
	if got := sp.ResumeCursor("journald"); got != "c3" {
		t.Fatalf("shutdown flush lost the tail: newest cursor = %q", got)
	}
}
