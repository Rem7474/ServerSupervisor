// Package opaquetoken generates and parses the random bearer tokens the server
// issues to machines: "<prefix><id>_<secret>". The id is public (lookup and
// display); only the SHA-256 of the whole token is stored. A token carries 256
// bits of entropy, so a fast unsalted hash is enough.
package opaquetoken

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

const (
	idLen     = 8
	secretLen = 43 // 32 bytes, base64url without padding
)

var idEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// Generate returns a new token and its public lookup part (prefix + id).
func Generate(prefix string) (token, lookup string) {
	raw := make([]byte, 5+32)
	_, _ = rand.Read(raw) // never fails: crypto/rand aborts the process instead
	lookup = prefix + strings.ToLower(idEncoding.EncodeToString(raw[:5]))
	return lookup + "_" + base64.RawURLEncoding.EncodeToString(raw[5:]), lookup
}

// Parse checks the shape of a presented token and returns its lookup part. It
// does no I/O, so malformed input never reaches the database.
func Parse(prefix, token string) (lookup string, ok bool) {
	rest, found := strings.CutPrefix(token, prefix)
	if !found || len(rest) != idLen+1+secretLen || rest[idLen] != '_' {
		return "", false
	}
	for _, r := range rest[:idLen] {
		if (r < 'a' || r > 'z') && (r < '2' || r > '7') {
			return "", false
		}
	}
	if _, err := base64.RawURLEncoding.DecodeString(rest[idLen+1:]); err != nil {
		return "", false
	}
	return prefix + rest[:idLen], true
}

// Hash returns the hex SHA-256 stored in place of a token.
func Hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Matches compares a presented token with a stored hash in constant time.
func Matches(token, storedHash string) bool {
	return subtle.ConstantTimeCompare([]byte(Hash(token)), []byte(storedHash)) == 1
}
