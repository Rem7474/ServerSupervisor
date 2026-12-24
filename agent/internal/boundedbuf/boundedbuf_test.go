package boundedbuf

import (
	"strings"
	"testing"
)

func TestBufferKeepsEverythingUnderTheLimit(t *testing.T) {
	b := New(10)
	for _, s := range []string{"abc", "defg", "hij"} {
		_, _ = b.WriteString(s)
	}
	if got := b.String(); got != "abcdefghij" || b.Truncated() {
		t.Fatalf("got %q truncated=%v", got, b.Truncated())
	}
}

func TestBufferKeepsBothEndsPastTheLimit(t *testing.T) {
	// Same stream, cut differently: the kept bytes must not depend on it.
	const stream = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	for _, step := range []int{1, 3, 7, len(stream)} {
		b := New(10)
		for i := 0; i < len(stream); i += step {
			_, _ = b.WriteString(stream[i:min(i+step, len(stream))])
		}
		want := "01234\n[... 26 bytes omitted ...]\nVWXYZ"
		if got := b.String(); got != want {
			t.Errorf("step %d: got %q, want %q", step, got, want)
		}
	}
}

func TestBufferMemoryStaysBounded(t *testing.T) {
	b := New(1000)
	chunk := strings.Repeat("x", 4096)
	for range 5000 {
		_, _ = b.WriteString(chunk)
	}
	if n := len(b.String()); n > 1100 {
		t.Fatalf("kept %d bytes for a limit of 1000", n)
	}
}
