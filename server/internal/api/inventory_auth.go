package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/handlers"
)

// InventoryAuthenticator resolves an inventory token to its target.
type InventoryAuthenticator interface {
	Authenticate(ctx context.Context, token, ip string) (targetID string, err error)
}

// newInventoryRateLimiter allows one report a minute per target, with a burst
// for restarts: an agent sends one every six hours.
func newInventoryRateLimiter() *IPRateLimiter {
	rl := NewIPRateLimiter(1, 5)
	rl.rps = rate.Every(time.Minute)
	return rl
}

// InventoryTokenMiddleware accepts inventory tokens only: a session, an API
// key, an agent key or an OAuth token is refused.
func InventoryTokenMiddleware(auth InventoryAuthenticator, rl *IPRateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		scheme, token, _ := strings.Cut(c.GetHeader("Authorization"), " ")
		if !strings.EqualFold(scheme, "Bearer") {
			token = ""
		}
		target, err := auth.Authenticate(c.Request.Context(), strings.TrimSpace(token), c.ClientIP())
		if err != nil {
			abortAPIError(c, apperr.From(err))
			return
		}
		if !rl.Allow(target) {
			c.Header("Retry-After", "60")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "rate limit exceeded"})
			return
		}
		c.Set(handlers.InventoryTargetKey, target)
		c.Next()
	}
}
