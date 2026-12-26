package inventory

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/serversupervisor/agent/internal/config"
)

type fakeServer struct {
	*httptest.Server
	valid             string // token accepted
	enrolled, stored  int
	blocked, redirect bool
}

func newServer(t *testing.T) *fakeServer {
	f := &fakeServer{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/agent/inventory/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "agent-key" || f.blocked {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		f.enrolled++
		f.valid = fmt.Sprintf("ssi_%d", f.enrolled)
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprintf(w, `{"token":%q}`, f.valid)
	})
	mux.HandleFunc("POST /api/agent/inventory", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "" {
			t.Error("the agent key was sent with the inventory")
		}
		if f.redirect {
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
			return
		}
		if f.valid == "" || r.Header.Get("Authorization") != "Bearer "+f.valid {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.stored++
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/elsewhere", func(http.ResponseWriter, *http.Request) { t.Error("redirect followed") })
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func pusher(t *testing.T, f *fakeServer) (*Pusher, *config.Config) {
	cfg := &config.Config{ServerURL: f.URL, APIKey: "agent-key", InventoryTokenFile: filepath.Join(t.TempDir(), "d", "token")}
	p := NewPusher(cfg, "1", nil)
	p.collect = func(context.Context) Report { return Report{Schema: 1} }
	return p, cfg
}

func TestPush_EnrollsOnceAndKeepsItsToken(t *testing.T) {
	f := newServer(t)
	p, cfg := pusher(t, f)
	ctx := context.Background()
	for range 2 {
		if err := p.Push(ctx); err != nil {
			t.Fatal(err)
		}
	}
	fi, err := os.Stat(cfg.InventoryTokenFile)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("token file: %v %v", fi, err)
	}
	restarted := NewPusher(cfg, "1", nil)
	restarted.collect = p.collect
	if err := restarted.Push(ctx); err != nil || f.enrolled != 1 || f.stored != 3 {
		t.Fatalf("after a restart: %v, enrolled %d, stored %d", err, f.enrolled, f.stored)
	}

	f.valid = "ssi_replaced"
	if err := p.Push(ctx); err != nil || f.enrolled != 2 {
		t.Errorf("a replaced token must be renewed: %v, enrolled %d", err, f.enrolled)
	}
	f.valid, f.blocked = "", true
	if err := p.Push(ctx); !errors.Is(err, errBlocked) {
		t.Errorf("revoked: %v", err)
	}
	f.blocked, f.valid, f.redirect = false, p.token, true
	if err := p.Push(ctx); err == nil {
		t.Error("a redirect is not a success")
	}
}

func TestPush_ManualTokenIsNeverExchanged(t *testing.T) {
	f := newServer(t)
	p, cfg := pusher(t, f)
	cfg.InventoryToken = "ssi_manual"
	if err := p.Push(context.Background()); !errors.Is(err, errBlocked) || f.enrolled != 0 {
		t.Errorf("%v, enrolled %d", err, f.enrolled)
	}
}

func TestPush_OlderServer(t *testing.T) {
	f := newServer(t)
	p, cfg := pusher(t, f)
	cfg.ServerURL += "/missing"
	if err := p.Push(context.Background()); !errors.Is(err, errTooOld) {
		t.Errorf("got %v", err)
	}
}
