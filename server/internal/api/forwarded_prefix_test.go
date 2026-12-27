package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// A redirect to the address without its trailing slash stays on this server,
// whatever prefix the request claims.
func TestTrailingSlashRedirectIgnoresForwardedPrefix(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/:page/list", func(c *gin.Context) { c.Status(http.StatusOK) })
	h := WithoutForwardedPrefix(r)

	for _, prefix := range []string{"", "!", "evil", "//evil.example"} {
		req := httptest.NewRequest(http.MethodGet, "/evil.example/list/", nil)
		if prefix != "" {
			req.Header.Set("X-Forwarded-Prefix", prefix)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if got := w.Header().Get("Location"); w.Code != http.StatusMovedPermanently || got != "/evil.example/list" {
			t.Errorf("prefix %q: got %d to %q, want 301 to /evil.example/list", prefix, w.Code, got)
		}
	}
}
