package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/serversupervisor/server/internal/handlers"
)

// Pull requests can come from private repositories: every route refuses the
// other roles before reaching its handler.
func TestPullRequestRoutesAreAdminOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, role := range []string{"viewer", "operator", ""} {
		r := gin.New()
		g := r.Group("/api/v1")
		g.Use(func(c *gin.Context) { c.Set("role", role) })
		registerPullRequestRoutes(g, &handlers.PullRequestsHandler{})
		routes := r.Routes()
		if len(routes) == 0 {
			t.Fatal("no route registered")
		}
		for _, route := range routes {
			w := httptest.NewRecorder()
			path := strings.ReplaceAll(route.Path, ":id", "1")
			r.ServeHTTP(w, httptest.NewRequest(route.Method, path, nil))
			if w.Code != http.StatusForbidden {
				t.Errorf("%q %s %s = %d, want 403", role, route.Method, route.Path, w.Code)
			}
		}
	}
}
