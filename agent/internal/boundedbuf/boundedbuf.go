// Package boundedbuf captures command output without letting a chatty or
// endless process exhaust the agent's memory.
package boundedbuf

import (
	"fmt"
	"sync"
)

// MaxCaptured is the default number of output bytes kept per command.
const MaxCaptured = 2 << 20

// Buffer keeps the beginning and the end of what is written to it, up to max
// bytes, and says how much was dropped in between: an error is usually at one
// of the two ends. The zero value keeps MaxCaptured bytes. Safe for concurrent
// use.
type Buffer struct {
	mu      sync.Mutex
	max     int
	head    []byte
	tail    []byte
	pos     int // next write position in tail once it is full
	dropped int64
}

// New returns a buffer keeping at most limit bytes.
func New(limit int) *Buffer { return &Buffer{max: limit} }

func (b *Buffer) half() int {
	if b.max <= 0 {
		b.max = MaxCaptured
	}
	return max(b.max/2, 1)
}

// Write never fails; it satisfies io.Writer.
func (b *Buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, half := len(p), b.half()
	if room := half - len(b.head); room > 0 {
		take := min(room, len(p))
		b.head = append(b.head, p[:take]...)
		p = p[take:]
	}
	if len(p) > half {
		b.dropped += int64(len(p) - half)
		p = p[len(p)-half:]
	}
	if room := half - len(b.tail); room > 0 {
		take := min(room, len(p))
		b.tail = append(b.tail, p[:take]...)
		p = p[take:]
	}
	for len(p) > 0 {
		c := copy(b.tail[b.pos:], p)
		b.pos = (b.pos + c) % half
		b.dropped += int64(c)
		p = p[c:]
	}
	return n, nil
}

// WriteString appends s.
func (b *Buffer) WriteString(s string) (int, error) { return b.Write([]byte(s)) }

// Truncated reports whether anything was dropped.
func (b *Buffer) Truncated() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.dropped > 0
}

// String returns the captured output, with a marker where bytes were dropped.
func (b *Buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	tail := string(b.tail[b.pos:]) + string(b.tail[:b.pos])
	if b.dropped == 0 {
		return string(b.head) + tail
	}
	return string(b.head) + fmt.Sprintf("\n[... %d bytes omitted ...]\n", b.dropped) + tail
}
