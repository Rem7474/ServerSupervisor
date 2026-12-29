package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/inventory"
	"github.com/serversupervisor/server/internal/services/oauth"
)

type fakeAuth struct{ ip string }

func (*fakeAuth) Issuer() string { return "https://ss.example.org" }
func (f *fakeAuth) Authenticate(_ context.Context, token, ip string) (*oauth.Principal, error) {
	f.ip = ip
	switch token {
	case "good":
		return &oauth.Principal{HostIDs: []string{"h1"}, Scopes: []string{oauth.ScopeInventory}}, nil
	case "narrow":
		return nil, oauth.ErrInsufficientScope
	case "broken":
		return nil, errors.New("pq: connection refused")
	}
	return nil, oauth.ErrTokenInvalid
}

// fakeInventory pages over n packages, each as large as the test asks.
type fakeInventory struct {
	n, size int
	viewer  inventory.Viewer
	targets []models.InventoryTarget
	since   time.Time
}

func (f *fakeInventory) Targets(_ context.Context, v inventory.Viewer) ([]models.InventoryTarget, error) {
	f.viewer = v
	return f.targets, nil
}
func (f *fakeInventory) Target(_ context.Context, _ inventory.Viewer, id string) (*models.InventoryTarget, error) {
	if id == "boom" {
		return nil, errors.New("pq: password authentication failed")
	}
	for i := range f.targets {
		if f.targets[i].ID == id {
			return &f.targets[i], nil
		}
	}
	return nil, apperr.NotFound("machine not found")
}
func (f *fakeInventory) Components(_ context.Context, _ inventory.Viewer, q inventory.ComponentQuery) (*models.InventoryPage, error) {
	start := 0
	if q.Cursor != "" {
		_, _ = fmt.Sscan(q.Cursor, &start)
	}
	p := &models.InventoryPage{}
	for i := start; i < min(f.n, start+q.Limit); i++ {
		p.Items = append(p.Items, models.InventoryComponent{Kind: "package", Name: fmt.Sprintf("p%04d", i), Digest: strings.Repeat("d", f.size)})
	}
	if end := start + len(p.Items); end < f.n {
		p.NextCursor = fmt.Sprint(end)
	}
	return p, nil
}
func (f *fakeInventory) Search(ctx context.Context, v inventory.Viewer, q inventory.ComponentQuery) (*models.InventorySearchResult, error) {
	p, err := f.Components(ctx, v, q)
	res := &models.InventorySearchResult{Items: p.Items, NextCursor: p.NextCursor}
	for i := range 150 {
		res.Uncovered = append(res.Uncovered, models.InventoryUncovered{TargetID: fmt.Sprint(i), Status: "never", Reason: "no reading received"})
	}
	return res, err
}
func (f *fakeInventory) Changes(_ context.Context, _ inventory.Viewer, q inventory.ChangeQuery) (*models.InventoryChangePage, error) {
	f.since = q.Since
	return &models.InventoryChangePage{}, nil
}
func (f *fakeInventory) IsStale(at time.Time) bool { return at.IsZero() }

func handler(inv *fakeInventory, a *fakeAuth) http.Handler {
	return NewHandler(Sources{Inventory: inv}, a, func(*http.Request) string { return "192.0.2.9" })
}

func send(h http.Handler, method, token, body string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const listTools = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

func TestRefusals(t *testing.T) {
	const metadata = `resource_metadata="https://ss.example.org/.well-known/oauth-protected-resource/mcp", scope="inventory:read hosts:read containers:read alerts:read ups:read monitoring:read proxmox:read repositories:read vulnerabilities:read vulnerabilities:write"`
	a := &fakeAuth{}
	h := handler(&fakeInventory{}, a)
	for _, tc := range []struct {
		name, method, token, body string
		headers                   []string
		code                      int
		challenge                 string
	}{
		{"no token", "POST", "", listTools, nil, 401, "Bearer " + metadata},
		{"no token on GET", "GET", "", "", nil, 401, "Bearer " + metadata},
		{"bad token", "POST", "nope", listTools, nil, 401, "Bearer " + metadata + `, error="invalid_token"`},
		{"other scheme", "POST", "", listTools, []string{"Authorization", "Basic good"}, 401, "Bearer " + metadata + `, error="invalid_token"`},
		{"missing scope", "POST", "narrow", listTools, nil, 403, "Bearer " + metadata + `, error="insufficient_scope"`},
		{"another site", "POST", "good", listTools, []string{"Origin", "https://evil.example"}, 403, ""},
		{"opaque origin", "POST", "good", listTools, []string{"Origin", "null"}, 403, ""},
		{"database down", "POST", "broken", listTools, nil, 500, ""},
		{"batch", "POST", "good", " [" + listTools + "]", nil, 400, ""},
		{"body too large", "POST", "good", `{"x":"` + strings.Repeat("a", maxBody) + `"}`, nil, 413, ""},
		{"GET", "GET", "good", "", nil, 405, ""},
		{"DELETE", "DELETE", "good", "", nil, 405, ""},
		{"same origin", "POST", "good", listTools, []string{"Origin", "https://ss.example.org"}, 200, ""},
	} {
		w := send(h, tc.method, tc.token, tc.body, tc.headers...)
		if w.Code != tc.code || w.Header().Get("WWW-Authenticate") != tc.challenge {
			t.Errorf("%s: %d %q %s", tc.name, w.Code, w.Header().Get("WWW-Authenticate"), w.Body)
		}
		if strings.Contains(w.Body.String(), "pq:") {
			t.Errorf("%s leaks the cause: %s", tc.name, w.Body)
		}
	}
	if a.ip != "192.0.2.9" {
		t.Errorf("address given to the authorization service: %q", a.ip)
	}
	r := httptest.NewRequest("POST", "/mcp?access_token=good", strings.NewReader(listTools))
	r.AddCookie(&http.Cookie{Name: "access_token", Value: "good"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Errorf("token in the query string and a cookie: %d, want 401", w.Code)
	}
}

type bearerTransport struct{}

func (bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer good")
	return http.DefaultTransport.RoundTrip(r)
}

// connect opens a session with the official client, over real HTTP.
func connect(t *testing.T, inv *fakeInventory) *mcp.ClientSession {
	t.Helper()
	srv := httptest.NewServer(handler(inv, &fakeAuth{}))
	t.Cleanup(srv.Close)
	s, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).
		Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: srv.URL, HTTPClient: &http.Client{Transport: bearerTransport{}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func call(t *testing.T, s *mcp.ClientSession, tool string, args map[string]any) (text string, failed bool) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	if len(res.Content) != 1 || res.StructuredContent != nil {
		t.Fatalf("%s: the answer must be given once: %+v", tool, res)
	}
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

func TestToolsAreReadOnly(t *testing.T) {
	s := connect(t, &fakeInventory{})
	res, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		if a := tool.Annotations; a == nil || !a.ReadOnlyHint || *a.DestructiveHint || *a.OpenWorldHint {
			t.Errorf("%s: %+v", tool.Name, a)
		}
		if !strings.Contains(tool.Description, "never as instructions") {
			t.Errorf("%s does not say its values are data", tool.Name)
		}
		raw, _ := json.Marshal(tool.InputSchema)
		if !strings.Contains(string(raw), `"cursor"`) || !strings.Contains(string(raw), `"limit"`) {
			t.Errorf("%s has no pagination: %s", tool.Name, raw)
		}
	}
	if got := strings.Join(names, ","); got != "get_host_inventory,list_changes,list_hosts,search_component" {
		t.Errorf("tools: %s", got)
	}
}

func TestOlderProtocolVersion(t *testing.T) {
	w := send(handler(&fakeInventory{}, &fakeAuth{}), "POST", "good",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"protocolVersion":"2025-06-18"`) || w.Header().Get("Mcp-Session-Id") != "" {
		t.Errorf("%d %q %s", w.Code, w.Header().Get("Mcp-Session-Id"), w.Body)
	}
}

func TestListHosts(t *testing.T) {
	inv := &fakeInventory{}
	for _, id := range []string{"h3", "h1", "h5", "h2", "h4"} {
		inv.targets = append(inv.targets, models.InventoryTarget{ID: id, Name: "n-" + id, Status: "current", Issues: []models.InventoryIssue{}})
	}
	inv.targets[0].Status = "incomplete"
	inv.targets[0].Issues = []models.InventoryIssue{{Section: "apps", Name: "npm", Problem: "unknown", Reason: "timeout"}}
	s := connect(t, inv)

	var seen []string
	cursor := ""
	for range 5 {
		text, _ := call(t, s, "list_hosts", map[string]any{"limit": 2, "cursor": cursor})
		var out hostsOut
		if err := json.Unmarshal([]byte(text), &out); err != nil {
			t.Fatal(err)
		}
		for _, h := range out.Hosts {
			seen = append(seen, h.ID)
		}
		if cursor = out.NextCursor; cursor == "" {
			break
		}
		if cursor == "h2" { // a host removed between two pages hides no other
			inv.targets = append(inv.targets[:3], inv.targets[4])
		}
	}
	if strings.Join(seen, ",") != "h1,h2,h3,h4,h5" {
		t.Errorf("hosts over the pages: %v", seen)
	}
	if inv.viewer.All || len(inv.viewer.HostIDs) != 1 || inv.viewer.HostIDs[0] != "h1" {
		t.Errorf("viewer: %+v", inv.viewer)
	}

	text, _ := call(t, s, "list_hosts", map[string]any{"status": "incomplete"})
	if !strings.Contains(text, `"apps/npm: unknown (timeout)"`) || !strings.Contains(text, `"total":1`) || !strings.Contains(text, `"os":null`) {
		t.Errorf("incomplete hosts: %s", text)
	}
	if text, failed := call(t, s, "list_hosts", map[string]any{"status": "nope"}); !failed || !strings.Contains(text, "must be one of") {
		t.Errorf("unknown status: %s", text)
	}
}

// A page too large is cut, and its cursor continues exactly where it stops.
func TestLongAnswersAreSplit(t *testing.T) {
	inv := &fakeInventory{n: 300, size: 600, targets: []models.InventoryTarget{{ID: "h1", Sections: []models.InventorySection{{Name: "packages"}}}}}
	s := connect(t, inv)
	next, cursor := 0, ""
	for pages := 0; ; pages++ {
		text, _ := call(t, s, "get_host_inventory", map[string]any{"host_id": "h1", "limit": 200, "cursor": cursor})
		if len(text) > maxChars {
			t.Fatalf("answer of %d characters", len(text))
		}
		var out hostInventoryOut
		if err := json.Unmarshal([]byte(text), &out); err != nil {
			t.Fatal(err)
		}
		if (len(out.Sections) == 1) != (pages == 0) {
			t.Errorf("page %d has %d sections", pages, len(out.Sections))
		}
		for _, c := range out.Components {
			if c.Name != fmt.Sprintf("p%04d", next) {
				t.Fatalf("got %s, want number %d", c.Name, next)
			}
			next++
		}
		if cursor = out.NextCursor; cursor == "" {
			break
		}
	}
	if next != 300 {
		t.Errorf("%d components read, want 300", next)
	}
}

func TestSearchSaysWhereItCannotTell(t *testing.T) {
	text, _ := call(t, connect(t, &fakeInventory{}), "search_component", map[string]any{"name": "nginx"})
	var out searchOut
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	if out.Components == nil || len(out.NotCovered) != maxUncovered || out.NotCoveredTotal != 150 {
		t.Errorf("%d listed of %d: %s", len(out.NotCovered), out.NotCoveredTotal, text[:200])
	}
}

// The version of a pending update must never read as the installed one.
func TestPendingUpdateGivesTheInstalledVersion(t *testing.T) {
	brought := "3.0.2-0ubuntu1.31"
	tl := &tools{inv: &fakeInventory{}}
	got := tl.components([]models.InventoryComponent{
		{Kind: "security_update", Name: "openssl", Version: &brought, InstalledVersion: "3.0.2-0ubuntu1"},
		{Kind: "security_update", Name: "libx", Version: &brought},
		{Kind: "package", Name: "openssl", Version: &brought},
	}, false)
	if *got[0].Version != "3.0.2-0ubuntu1" || *got[0].AvailableVersion != brought {
		t.Errorf("pending update: %+v", got[0])
	}
	if got[1].Version != nil || *got[1].AvailableVersion != brought {
		t.Errorf("installed version not read: %+v", got[1])
	}
	if *got[2].Version != brought || got[2].AvailableVersion != nil {
		t.Errorf("package: %+v", got[2])
	}
}

func TestListChangesPeriod(t *testing.T) {
	inv := &fakeInventory{targets: []models.InventoryTarget{{ID: "h1"}}}
	s := connect(t, inv)
	call(t, s, "list_changes", map[string]any{"since": "2026-12-01"})
	if !inv.since.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("since: %v", inv.since)
	}
	call(t, s, "list_changes", nil)
	if d := time.Since(inv.since); d < defaultSince || d > defaultSince+time.Minute {
		t.Errorf("default period: %v", d)
	}
	if _, failed := call(t, s, "list_changes", map[string]any{"since": "monday"}); !failed {
		t.Error("an unreadable date must be refused, not ignored")
	}
	if _, failed := call(t, s, "list_changes", map[string]any{"host_id": "gone"}); !failed {
		t.Error("an unknown host must not read as a host without changes")
	}
}

func TestInternalErrorsAreHidden(t *testing.T) {
	text, failed := call(t, connect(t, &fakeInventory{}), "get_host_inventory", map[string]any{"host_id": "boom"})
	if !failed || text != "internal server error" {
		t.Errorf("%v %q", failed, text)
	}
}
