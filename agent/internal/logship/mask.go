// Package logship collects log lines (journald, Docker), masks secrets, spools
// them on disk and ships them to the server. The cursor of a source only moves
// after the server acknowledged the batch holding its lines (HTTP 204), so a
// crash or an outage re-sends rather than loses.
package logship

import "github.com/serversupervisor/agent/internal/security"

// Mask redacts known secret shapes from a log message before it leaves the host.
func Mask(msg string) string { return security.MaskText(msg) }
