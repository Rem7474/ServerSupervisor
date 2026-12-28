package gitprovider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A credential never follows a link or a redirect out of the API it is for.
func TestCredentialStaysOnItsHost(t *testing.T) {
	var leaked []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = append(leaked, r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`[]`))
	}))
	defer other.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user/repos" {
			w.Header().Set("Link", `<`+other.URL+`/page2>; rel="next"`)
			_, _ = w.Write([]byte(`[]`))
			return
		}
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusMovedPermanently)
	}))
	defer api.Close()

	reader := NewGitHubAt(api.URL, nil).TokenReader("secret")
	if _, err := reader.ListRepositories(context.Background()); err == nil {
		t.Error("a next page on another host was followed")
	}
	if _, err := reader.GetRepository(context.Background(), "octo", "app"); err == nil {
		t.Error("a redirect to another host was followed")
	}
	if len(leaked) != 0 {
		t.Errorf("requests reached the other host with %q", leaked)
	}
}
