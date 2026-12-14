package logship

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	docker "github.com/fsouza/go-dockerclient"
)

// fakeDaemon answers the three Docker Engine endpoints the adapter uses.
func fakeDaemon(t *testing.T, logsBody []byte) (api DockerAPI, queries chan string) {
	t.Helper()
	queries = make(chan string, 4)
	mux := http.NewServeMux()
	mux.HandleFunc("/containers/json", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"Id": "aaa"}, {"Id": "gone"}})
	})
	mux.HandleFunc("/containers/aaa/json", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Id": "aaa", "Name": "/web",
			"Config":     map[string]any{"Image": "nginx:1", "Tty": false, "Labels": map[string]string{"app": "x"}},
			"HostConfig": map[string]any{"LogConfig": map[string]any{"Type": "json-file"}},
			"State":      map[string]any{"StartedAt": "2026-01-02T03:04:05Z"},
		})
	})
	// A container that vanished between list and inspect is skipped.
	mux.HandleFunc("/containers/gone/json", func(w http.ResponseWriter, _ *http.Request) {
		http.NotFound(w, nil)
	})
	mux.HandleFunc("/containers/aaa/logs", func(w http.ResponseWriter, r *http.Request) {
		queries <- r.URL.RawQuery
		_, _ = w.Write(logsBody)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return NewDockerAPI(func() (*docker.Client, error) { return docker.NewClient(srv.URL) }), queries
}

func frame(stream byte, s string) []byte {
	h := make([]byte, 8)
	h[0] = stream
	binary.BigEndian.PutUint32(h[4:], uint32(len(s)))
	return append(h, s...)
}

func TestDockerAPIRunning(t *testing.T) {
	api, _ := fakeDaemon(t, nil)
	got, err := api.Running(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want only the inspectable container, got %+v", got)
	}
	c := got[0]
	if c.Name != "web" || c.ID != "aaa" || c.Image != "nginx:1" || c.LogDriver != "json-file" || c.TTY || c.Labels["app"] != "x" {
		t.Fatalf("unexpected info: %+v", c)
	}
	if !c.StartedAt.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Fatalf("StartedAt = %v", c.StartedAt)
	}
}

func TestDockerAPIFollowSplitsStreams(t *testing.T) {
	body := append(frame(1, "2026-01-02T03:04:06Z out\n"), frame(2, "2026-01-02T03:04:07Z err\n")...)
	api, queries := fakeDaemon(t, body)
	var out, errb bytes.Buffer
	since := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	if err := api.Follow(context.Background(), ContainerInfo{ID: "aaa"}, since, &out, &errb); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "out") || strings.Contains(out.String(), "err") {
		t.Fatalf("stdout = %q", out.String())
	}
	if !strings.Contains(errb.String(), "err") || strings.Contains(errb.String(), "out") {
		t.Fatalf("stderr = %q", errb.String())
	}
	q := <-queries
	for _, want := range []string{"follow=1", "timestamps=1", "since=" + "1767323040"} {
		if !strings.Contains(q, want) {
			t.Fatalf("query %q lacks %q", q, want)
		}
	}
}

func TestDockerAPIClientError(t *testing.T) {
	api := NewDockerAPI(func() (*docker.Client, error) { return nil, context.Canceled })
	if _, err := api.Running(context.Background()); err == nil {
		t.Fatal("Running should surface the client error")
	}
	if err := api.Follow(context.Background(), ContainerInfo{}, time.Time{}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("Follow should surface the client error")
	}
}
