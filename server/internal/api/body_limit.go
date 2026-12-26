package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

const defaultMaxBody = 2 << 20

// bodyLimits lists the routes whose body may exceed defaultMaxBody. Handlers
// that set a stricter limit of their own keep it.
var bodyLimits = map[string]int64{
	"/api/agent/report":                5 << 20,
	"/api/agent/apt-status":            5 << 20,
	"/api/agent/restic-status":         5 << 20,
	"/api/agent/command/result":        16 << 20,
	"/api/v1/webhooks/git/:id/receive": 5 << 20,
	"/api/agent/logs":                  -1, // LOGS_MAX_BATCH_BYTES, enforced by the handler
}

// BodyLimitMiddleware bounds every request body: 413 when the announced length
// is over the limit, a read error past it for a body of unknown length.
func BodyLimitMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		limit, ok := bodyLimits[c.FullPath()]
		if !ok {
			limit = defaultMaxBody
		}
		if limit < 0 || c.Request.Body == nil {
			c.Next()
			return
		}
		if c.Request.ContentLength > limit {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}
