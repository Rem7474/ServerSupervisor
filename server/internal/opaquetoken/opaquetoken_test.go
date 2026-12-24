package opaquetoken

import (
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	token, lookup := Generate("ssi_")
	got, ok := Parse("ssi_", token)
	if !ok || got != lookup {
		t.Fatalf("Parse = %q %v, want %q", got, ok, lookup)
	}
	if !Matches(token, Hash(token)) {
		t.Error("a token must match its own hash")
	}
	other, _ := Generate("ssi_")
	if Matches(other, Hash(token)) {
		t.Error("another token must not match")
	}
}

func TestParseRejects(t *testing.T) {
	token, _ := Generate("ssi_")
	for name, bad := range map[string]string{
		"other family":  "ssk_" + token[4:],
		"truncated":     token[:len(token)-1],
		"extended":      token + "a",
		"no separator":  strings.Replace(token, "_", "-", 2),
		"uppercase id":  "ssi_ABCDEFGH" + token[12:],
		"not base64url": token[:len(token)-1] + "!",
		"empty":         "",
	} {
		if _, ok := Parse("ssi_", bad); ok {
			t.Errorf("%s accepted: %q", name, bad)
		}
	}
}
