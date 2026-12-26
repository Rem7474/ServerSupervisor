package api

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gingzip "github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

func TestGzipMiddlewareAllResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gingzip.Gzip(gingzip.DefaultCompression))

	r.GET("/data-empty", func(c *gin.Context) { c.Data(http.StatusOK, "application/json", []byte("")) })
	r.GET("/data-empty-array", func(c *gin.Context) { c.Data(http.StatusOK, "application/json", []byte("[]")) })
	r.GET("/data-small", func(c *gin.Context) { c.Data(http.StatusOK, "application/json", []byte(`[{"id":"a","name":"b"}]`)) })
	r.GET("/data-medium", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json", []byte("["+strings.Repeat(`{"id":"task-1","name":"Backup"},`, 40)+"{}]"))
	})
	r.GET("/json-empty-array", func(c *gin.Context) { c.JSON(http.StatusOK, []string{}) })
	r.GET("/no-content", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	r.GET("/not-found", func(c *gin.Context) { c.JSON(http.StatusNotFound, gin.H{"error": "not found"}) })

	srv := httptest.NewServer(r)
	defer srv.Close()

	client := &http.Client{Transport: &http.Transport{DisableCompression: true}}
	tests := []struct {
		path       string
		wantStatus int
		wantBody   string
	}{
		{"/data-empty", http.StatusOK, ""},
		{"/data-empty-array", http.StatusOK, "[]"},
		{"/data-small", http.StatusOK, `[{"id":"a","name":"b"}]`},
		{"/data-medium", http.StatusOK, "[" + strings.Repeat(`{"id":"task-1","name":"Backup"},`, 40) + "{}]"},
		{"/json-empty-array", http.StatusOK, "[]"},
		{"/no-content", http.StatusNoContent, ""},
		{"/not-found", http.StatusNotFound, `{"error":"not found"}`},
	}

	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodGet, srv.URL+tc.path, nil)
			req.Header.Set("Accept-Encoding", "gzip")
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status=%d, want %d", resp.StatusCode, tc.wantStatus)
			}

			raw, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatalf("read failed: %v", err)
			}

			got := string(raw)
			if resp.Header.Get("Content-Encoding") == "gzip" {
				zr, err := gzip.NewReader(strings.NewReader(got))
				if err != nil {
					t.Fatalf("gzip.NewReader failed (ERR_CONTENT_DECODING_FAILED): %v (rawLen=%d)", err, len(raw))
				}
				defer zr.Close()
				decoded, err := io.ReadAll(zr)
				if err != nil {
					t.Fatalf("gzip read failed: %v", err)
				}
				got = string(decoded)
			}

			if got != tc.wantBody {
				t.Fatalf("body=%q, want %q", got, tc.wantBody)
			}
		})
	}
}
