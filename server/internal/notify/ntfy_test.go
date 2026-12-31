package notify

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/serversupervisor/server/internal/config"
)

func TestSendNtfyClickHeader(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Click"))
	}))
	defer srv.Close()

	for _, click := range []string{"https://ss.example/alerts", ""} {
		if err := New().SendNtfy(&config.Config{}, srv.URL, "t", "m", click); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 2 || got[0] != "https://ss.example/alerts" || got[1] != "" {
		t.Errorf("Click headers = %q", got)
	}
}
