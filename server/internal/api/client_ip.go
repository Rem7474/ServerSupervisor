package api

import (
	"log/slog"
	"net"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/serversupervisor/server/internal/logging"
)

// configureTrustedProxies makes gin's ClientIP read X-Forwarded-For only when
// the direct peer is one of the TRUSTED_PROXIES, and then take the rightmost
// address that is not itself a trusted proxy. The addresses further left are
// written by the caller, so using them would let anyone pick the IP that
// rate limiting, brute-force blocking and audit logs rely on. With an empty
// list the peer address is the client IP.
func configureTrustedProxies(r *gin.Engine, entries []string) {
	valid := make([]string, 0, len(entries))
	for _, n := range parseTrustedProxies(entries) {
		valid = append(valid, n.String())
	}
	if err := r.SetTrustedProxies(valid); err != nil {
		slog.Error("trusted proxies rejected, forwarding headers are ignored", "err", err)
		_ = r.SetTrustedProxies(nil)
	}
}

// parseTrustedProxies accepts IPs and CIDR ranges; an invalid entry is logged
// and skipped.
func parseTrustedProxies(values []string) []*net.IPNet {
	var nets []*net.IPNet
	for _, entry := range values {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if _, ipnet, err := net.ParseCIDR(entry); err == nil {
			nets = append(nets, ipnet)
			continue
		}
		ip := net.ParseIP(entry)
		if ip == nil {
			slog.Warn("ignoring invalid TRUSTED_PROXIES entry", "entry", logging.Sanitize(entry))
			continue
		}
		bits := 128
		if v4 := ip.To4(); v4 != nil {
			ip, bits = v4, 32
		}
		nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
	}
	return nets
}

// untrustedProxyWarning logs once when a private peer sends X-Forwarded-For
// without being in TRUSTED_PROXIES: every visitor then shares that peer's IP,
// so one person's failed logins block everybody.
func untrustedProxyWarning(entries []string) gin.HandlerFunc {
	trusted := parseTrustedProxies(entries)
	var once sync.Once
	return func(c *gin.Context) {
		if c.GetHeader("X-Forwarded-For") != "" {
			if peer := net.ParseIP(c.RemoteIP()); peer != nil && (peer.IsPrivate() || peer.IsLoopback()) && !containsIP(trusted, peer) {
				once.Do(func() {
					slog.Warn("X-Forwarded-For received from a proxy missing from TRUSTED_PROXIES: all its visitors share one IP",
						"proxy", peer.String())
				})
			}
		}
		c.Next()
	}
}

func containsIP(nets []*net.IPNet, ip net.IP) bool {
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
