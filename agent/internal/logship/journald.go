package logship

import (
	"bufio"
	"context"
	"encoding/json"
	"log/slog"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// SourceJournald is the cursor key of the journald source.
const SourceJournald = "journald"

// Line is one collected log line, ready to be batched.
type Line struct {
	JSON   []byte // complete JSON object (_time, _msg, fields)
	Source string
	Cursor string // source cursor right after this line
}

// JournalOptions are the user-facing knobs of the journald source.
type JournalOptions struct {
	MinPriority  int      // ship lines with PRIORITY <= this (0 emerg … 7 debug)
	ExcludeUnits []string // exact unit names or path.Match globs
	Bin          string   // journalctl binary (default "journalctl")
}

// Journald follows the systemd journal through a supervised journalctl.
type Journald struct {
	opt JournalOptions
}

func NewJournald(opt JournalOptions) *Journald {
	if opt.Bin == "" {
		opt.Bin = "journalctl"
	}
	return &Journald{opt: opt}
}

// Run follows the journal until ctx ends, restarting journalctl with backoff
// and resuming after the last cursor it handed to out. resume is the cursor
// persisted by the spool ("" = start at the end of the journal).
func (j *Journald) Run(ctx context.Context, resume string, out chan<- Line) {
	cursor := resume
	backoff := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		cursor = j.follow(ctx, cursor, out)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > time.Minute {
			backoff = time.Second
		}
		slog.Warn("journalctl exited, restarting", "backoff", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < time.Minute {
			backoff *= 2
		}
	}
}

func (j *Journald) follow(ctx context.Context, cursor string, out chan<- Line) string {
	args := []string{"-f", "-o", "json", "--no-pager"}
	if cursor != "" {
		args = append(args, "--after-cursor="+cursor)
	} else {
		args = append(args, "-n", "0")
	}
	cmd := exec.CommandContext(ctx, j.opt.Bin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		slog.Warn("journalctl pipe failed", "err", err)
		return cursor
	}
	if err := cmd.Start(); err != nil {
		slog.Warn("journalctl start failed", "err", err)
		return cursor
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line, cur, ok := j.convert(sc.Bytes())
		if cur != "" {
			cursor = cur
		}
		if !ok {
			// Filtered lines still advance the cursor, but only piggyback on
			// the next shipped line: no empty batches for ignored noise.
			continue
		}
		select {
		case out <- line:
		case <-ctx.Done():
			_ = cmd.Wait()
			return cursor
		}
	}
	_ = cmd.Wait()
	return cursor
}

// convert turns one `journalctl -o json` object into a Line. ok=false means the
// entry is filtered out; the returned cursor is valid either way.
func (j *Journald) convert(raw []byte) (Line, string, bool) {
	var e map[string]any
	if err := json.Unmarshal(raw, &e); err != nil {
		return Line{}, "", false
	}
	cursor, _ := e["__CURSOR"].(string)
	msg := journalString(e["MESSAGE"])
	if msg == "" {
		return Line{}, cursor, false
	}
	prio := 6
	if p, err := strconv.Atoi(journalString(e["PRIORITY"])); err == nil {
		prio = p
	}
	if prio > j.opt.MinPriority {
		return Line{}, cursor, false
	}
	unit := journalString(e["_SYSTEMD_UNIT"])
	ident := journalString(e["SYSLOG_IDENTIFIER"])
	if unit == "" {
		unit = ident
	}
	for _, pat := range j.opt.ExcludeUnits {
		if ok, _ := path.Match(pat, unit); ok {
			return Line{}, cursor, false
		}
	}
	ts := time.Now().UTC()
	if us, err := strconv.ParseInt(journalString(e["__REALTIME_TIMESTAMP"]), 10, 64); err == nil {
		ts = time.UnixMicro(us).UTC()
	}
	rec := map[string]string{
		"_time":    ts.Format(time.RFC3339Nano),
		"_msg":     Mask(msg),
		"source":   "journald",
		"unit":     unit,
		"priority": strconv.Itoa(prio),
	}
	for out, in := range map[string]string{"ident": "SYSLOG_IDENTIFIER", "pid": "_PID", "comm": "_COMM", "uid": "_UID", "transport": "_TRANSPORT"} {
		if v := journalString(e[in]); v != "" {
			rec[out] = v
		}
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return Line{}, cursor, false
	}
	return Line{JSON: b, Source: SourceJournald, Cursor: cursor}, cursor, true
}

// journalString reads a journald field: a string, or — for binary payloads —
// an array of byte values.
func journalString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []any:
		b := make([]byte, 0, len(x))
		for _, n := range x {
			if f, ok := n.(float64); ok {
				b = append(b, byte(f))
			}
		}
		if utf8.Valid(b) {
			return string(b)
		}
		return strings.ToValidUTF8(string(b), "\uFFFD")
	}
	return ""
}
