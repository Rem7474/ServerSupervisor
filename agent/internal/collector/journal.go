package collector

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/serversupervisor/agent/internal/boundedbuf"
)

// validServiceName matches valid systemd service names.
var validServiceName = regexp.MustCompile(`^[a-zA-Z0-9._:@\-]{1,256}$`)

// journalEntry represents a single journald log entry in --output=json format.
// journalctl emits one JSON object per line (NDJSON).
type journalEntry struct {
	RealtimeTimestamp string `json:"__REALTIME_TIMESTAMP"` // microseconds since epoch
	Message           string `json:"MESSAGE"`
	Priority          string `json:"PRIORITY"` // syslog priority 0-7
	SyslogIdentifier  string `json:"SYSLOG_IDENTIFIER"`
}

var priorityLabel = [8]string{"EMERG", "ALERT", "CRIT", "ERR", "WARN", "NOTICE", "INFO", "DEBUG"}

// newLineScanner reads lines of up to 1 MiB: past bufio's default of 64 KiB the
// scan stops and the command blocks on a full pipe until its timeout.
func newLineScanner(r io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	return sc
}

func formatJournalLine(e journalEntry) string {
	ts := time.Now().UTC()
	if usec, err := strconv.ParseInt(e.RealtimeTimestamp, 10, 64); err == nil {
		ts = time.UnixMicro(usec).UTC()
	}

	prio := "INFO"
	if p, err := strconv.Atoi(e.Priority); err == nil && p >= 0 && p < len(priorityLabel) {
		prio = priorityLabel[p]
	}

	if e.SyslogIdentifier != "" {
		return fmt.Sprintf("[%s] %s %s: %s", ts.Format(time.RFC3339), prio, e.SyslogIdentifier, e.Message)
	}
	return fmt.Sprintf("[%s] %s %s", ts.Format(time.RFC3339), prio, e.Message)
}

// ExecuteJournalctl streams systemd journal logs for a given service.
// Lines are passed to chunkCB as they arrive. Returns the full output and any error.
// journalctl --output=json is used for structured parsing; each JSON line is formatted
// as "[TIMESTAMP] PRIORITY IDENTIFIER: MESSAGE" before being forwarded.
func ExecuteJournalctl(serviceName string, chunkCB func(string)) (string, error) {
	if serviceName == "" {
		return "", fmt.Errorf("service name is required")
	}
	if !validServiceName.MatchString(serviceName) {
		return "", fmt.Errorf("invalid service name: %q", serviceName)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "journalctl",
		"-u", serviceName,
		"--no-pager",
		"-n", "200",
		"--output=json",
	)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("failed to open stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", fmt.Errorf("failed to open stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("failed to start journalctl: %w", err)
	}

	var builder boundedbuf.Buffer
	var outMu sync.Mutex
	emit := func(line string) {
		outMu.Lock()
		_, _ = builder.WriteString(line)
		outMu.Unlock()
		if chunkCB != nil {
			chunkCB(line)
		}
	}

	var stderrWg sync.WaitGroup
	stderrWg.Add(1)
	go func() {
		defer stderrWg.Done()
		errScanner := newLineScanner(stderr)
		for errScanner.Scan() {
			emit(errScanner.Text() + "\n")
		}
	}()

	scanner := newLineScanner(stdout)
	for scanner.Scan() {
		var entry journalEntry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			// Fallback: forward raw line as-is
			emit(scanner.Text() + "\n")
			continue
		}
		emit(formatJournalLine(entry) + "\n")
	}
	stderrWg.Wait()

	if err := cmd.Wait(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return builder.String(), fmt.Errorf("journalctl timed out after 30s")
		}
		return builder.String(), fmt.Errorf("journalctl exited: %w", err)
	}

	return builder.String(), nil
}
