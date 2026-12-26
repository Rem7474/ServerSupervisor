package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestClientIPIgnoresCallerSuppliedForwarding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name    string
		trusted []string
		peer    string
		xff     string
		want    string
	}{
		{"no proxy configured", nil, "203.0.113.9:1234", "1.1.1.1", "203.0.113.9"},
		{"peer is not the proxy", []string{"10.0.0.100"}, "203.0.113.9:1234", "1.1.1.1", "203.0.113.9"},
		{"proxy appends the real address after a forged one", []string{"10.0.0.100"}, "10.0.0.100:1234", "1.1.1.1, 198.51.100.7", "198.51.100.7"},
		{"chain of trusted proxies", []string{"10.0.0.0/24"}, "10.0.0.100:1234", "1.1.1.1, 198.51.100.7, 10.0.0.5", "198.51.100.7"},
		{"invalid entry does not widen the trust", []string{"nonsense"}, "10.0.0.100:1234", "1.1.1.1", "10.0.0.100"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			configureTrustedProxies(r, tc.trusted)
			var got string
			r.GET("/", func(c *gin.Context) { got = c.ClientIP() })
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.peer
			req.Header.Set("X-Forwarded-For", tc.xff)
			r.ServeHTTP(httptest.NewRecorder(), req)
			if got != tc.want {
				t.Errorf("ClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRateLimitCannotBeEscapedWithForgedHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rl := NewIPRateLimiter(1, 1)
	defer rl.Stop()
	r := gin.New()
	configureTrustedProxies(r, []string{"10.0.0.100"})
	r.Use(RateLimiterMiddleware(rl))
	r.GET("/", func(c *gin.Context) { c.Status(http.StatusOK) })
	codes := make([]int, 0, 2)
	for _, forged := range []string{"1.1.1.1", "2.2.2.2"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "10.0.0.100:1"
		req.Header.Set("X-Forwarded-For", forged+", 198.51.100.7")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		codes = append(codes, w.Code)
	}
	if codes[0] != 200 || codes[1] != http.StatusTooManyRequests {
		t.Fatalf("codes = %v, want [200 429]", codes)
	}
}

func TestBodyLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(BodyLimitMiddleware())
	read := func(c *gin.Context) {
		n, err := io.Copy(io.Discard, c.Request.Body)
		if err != nil {
			c.String(http.StatusBadRequest, "%d", n)
			return
		}
		c.String(http.StatusOK, "%d", n)
	}
	r.POST("/api/auth/login", read)
	r.POST("/api/agent/report", read)

	send := func(path string, size int, chunked bool) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(strings.Repeat("a", size)))
		if chunked {
			req.ContentLength = -1
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}
	if got := send("/api/auth/login", defaultMaxBody, false); got != 200 {
		t.Errorf("body at the limit: %d", got)
	}
	if got := send("/api/auth/login", defaultMaxBody+1, false); got != http.StatusRequestEntityTooLarge {
		t.Errorf("announced oversize body: %d, want 413", got)
	}
	if got := send("/api/auth/login", defaultMaxBody+1, true); got != http.StatusBadRequest {
		t.Errorf("unannounced oversize body must fail to read, got %d", got)
	}
	if got := send("/api/agent/report", defaultMaxBody+1, false); got != 200 {
		t.Errorf("agent report keeps its larger limit, got %d", got)
	}
}
