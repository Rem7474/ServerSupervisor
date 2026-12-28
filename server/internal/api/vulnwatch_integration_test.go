package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/models"
	oauthsvc "github.com/serversupervisor/server/internal/services/oauth"
)

// TestSecurityWatch_EndToEnd drives the real router: who gets which tools, what
// they write, what they never touch, and what the web interface reads.
func TestSecurityWatch_EndToEnd(t *testing.T) {
	r, db, cfg := oauthRouter(t, true)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	admin := map[string]string{"Authorization": "Bearer " + sessionFor(t, db, cfg, "remy", models.RoleAdmin)}
	viewer := map[string]string{"Authorization": "Bearer " + sessionFor(t, db, cfg, "paul", models.RoleViewer)}
	for _, name := range []string{"remy", "paul"} {
		u, err := db.GetUserByUsername(ctx, name)
		must(err)
		_, _, err = db.SetUserMCPAccess(ctx, u.ID, true)
		must(err)
	}
	must(db.RegisterHost(ctx, &models.Host{ID: "web", Name: "web-01", IPAddress: "10.0.0.1", APIKey: "k"}))

	inUse := func(h map[string]string) bool {
		t.Helper()
		var f models.Features
		w := sendTo(r, http.MethodGet, "/api/v1/features", h, "")
		must(json.Unmarshal(w.Body.Bytes(), &f))
		return f.VulnWatch
	}
	rest := func(method, path, body string) (int, string) {
		w := sendTo(r, method, "/api/v1/security/watch"+path, admin, body)
		return w.Code, w.Body.String()
	}
	if inUse(admin) {
		t.Error("nothing to show yet")
	}
	for path, want := range map[string]string{
		"/items":            `[]`,
		"/items?status=all": `[]`,
		"/summary":          `{"last_run":null,"counts":{"p0":0,"p1":0,"p2":0,"p3":0},"accepted":0,"recently_closed":[]}`,
		"/runs":             `[]`,
		"/targets":          `[]`,
		"/context":          `{"body":"","version":0,"updated_at":null,"updated_by":""}`,
	} {
		if code, body := rest(http.MethodGet, path, ""); code != 200 || body != want {
			t.Errorf("GET %s: %d %s", path, code, body)
		}
	}
	// An application holding the right is enough to show the page.
	writer := accessToken(t, db, cfg, "remy", nil)
	if !inUse(admin) || inUse(viewer) {
		t.Error("a grant with the right shows the watch to administrators only")
	}

	if code, body := rest(http.MethodPut, "/context", `{"body":"Only <b>the web</b> is exposed.","version":0}`); code != 200 || !strings.Contains(body, `"version":1`) {
		t.Fatalf("context: %d %s", code, body)
	}
	if code, body := rest(http.MethodPut, "/context", `{"body":"x","version":0}`); code != 409 || !strings.Contains(body, "VULNWATCH_CONTEXT_CONFLICT") {
		t.Errorf("stale context: %d %s", code, body)
	}

	rpc := func(token, method, params string) string {
		w := sendTo(r, http.MethodPost, "/mcp", map[string]string{
			"Authorization": "Bearer " + token, "Content-Type": "application/json", "Accept": "application/json, text/event-stream",
		}, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":%s}`, method, params))
		return w.Body.String()
	}
	call := func(token, tool, args string) string {
		t.Helper()
		body := rpc(token, "tools/call", fmt.Sprintf(`{"name":%q,"arguments":%s}`, tool, args))
		var out struct {
			Result struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		if json.Unmarshal([]byte(body), &out) != nil || len(out.Result.Content) != 1 {
			return body
		}
		return out.Result.Content[0].Text
	}
	tools := func(token string) []string {
		t.Helper()
		var out struct {
			Result struct {
				Tools []struct {
					Name string `json:"name"`
				} `json:"tools"`
			} `json:"result"`
		}
		must(json.Unmarshal([]byte(rpc(token, "tools/list", `{}`)), &out))
		var names []string
		for _, tool := range out.Result.Tools {
			if strings.Contains(tool.Name, "vulnerabilit") || strings.Contains(tool.Name, "security") {
				names = append(names, tool.Name)
			}
		}
		slices.Sort(names)
		return names
	}
	all := []string{"get_security_watch", "list_vulnerabilities", "record_security_run", "upsert_vulnerability"}
	reader := accessToken(t, db, cfg, "remy", map[string]any{"scope": oauthsvc.ScopeVulnRead})
	old := accessToken(t, db, cfg, "remy", map[string]any{"scope": oauthsvc.ScopeInventory})
	for name, tc := range map[string]struct {
		token string
		want  []string
	}{
		"administrator":         {writer, all},
		"read only":             {reader, all[:2]},
		"earlier authorization": {old, nil},
		"non-administrator":     {accessToken(t, db, cfg, "paul", nil), nil},
	} {
		if got := tools(tc.token); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	if text := call(reader, "upsert_vulnerability", `{"product":"x","identifiers":["X"],"priority":"P1","status":"open"}`); !strings.Contains(text, "unknown tool") {
		t.Errorf("write with the read right: %s", text)
	}
	if text := rpc(reader, "initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"c","version":"1"}}`); !strings.Contains(text, "Everything is read-only") {
		t.Errorf("instructions of a reader: %s", text)
	}
	if text := rpc(writer, "initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"c","version":"1"}}`); strings.Contains(text, "Everything is read-only") {
		t.Errorf("instructions of a writer: %s", text)
	}

	dump := func() string {
		t.Helper()
		var out string
		must(db.QueryRow(ctx, `SELECT concat_ws('|', (SELECT jsonb_agg(to_jsonb(h)) FROM hosts h),
			(SELECT jsonb_agg(to_jsonb(c)) FROM remote_commands c), (SELECT jsonb_agg(to_jsonb(c)) FROM vulnwatch_context c))`).Scan(&out))
		return out
	}
	untouched := dump()

	item := `{"identifiers":["cve-2026-1"],"product":"Next.js","priority":"P1","status":"open",
		"machines":[{"host_id":"web","installed_version":"16.4.6"}],"action":"<script>alert(1)</script>","sources":["https://example.org/a"]}`
	if text := call(writer, "upsert_vulnerability", item); !strings.Contains(text, `"result":"created"`) || !strings.Contains(text, `"identifiers":["CVE-2026-1"]`) {
		t.Fatalf("create: %s", text)
	}
	if text := call(writer, "upsert_vulnerability", item); !strings.Contains(text, `"result":"unchanged","changed":[]`) {
		t.Errorf("replay: %s", text)
	}
	for name, args := range map[string]string{
		"javascript":   `{"id":1,"sources":["javascript:alert(1)"]}`,
		"http":         `{"id":1,"sources":["http://example.org"]}`,
		"credentials":  `{"id":1,"sources":["https://u:p@example.org"]}`,
		"accepted":     `{"id":1,"status":"accepted"}`,
		"unknown host": `{"id":1,"machines":[{"host_id":"nope"}]}`,
	} {
		if text := call(writer, "upsert_vulnerability", args); strings.Contains(text, `"result":`) {
			t.Errorf("%s accepted: %s", name, text)
		}
	}
	run := fmt.Sprintf(`{"run_date":%q,"verdict":"One P1.","undetailed_p3":3}`, time.Now().UTC().Format(time.DateOnly))
	if text := call(writer, "record_security_run", run); !strings.Contains(text, `"counts":{"p0":0,"p1":1,"p2":0,"p3":3}`) {
		t.Errorf("run: %s", text)
	}
	text := call(reader, "get_security_watch", `{}`)
	for _, want := range []string{`"context":"Only \u003cb\u003ethe web`, `"verdict":"One P1."`, `"products":["Next.js"]`, `"p3":3`} {
		if !strings.Contains(text, want) {
			t.Errorf("watch misses %s: %s", want, text)
		}
	}
	for args, found := range map[string]bool{
		`{}`: true, `{"product":"next.js","priority":"P1","host_id":"web","status":"open"}`: true,
		`{"priority":"P0"}`: false, `{"host_id":"other"}`: false, `{"status":"fixed"}`: false, `{"product":"Next"}`: false,
	} {
		if text := call(reader, "list_vulnerabilities", args); strings.Contains(text, `"total":1`) != found {
			t.Errorf("list %s: %s", args, text)
		}
	}
	if after := dump(); after != untouched {
		t.Errorf("a write reached beyond the watch:\n%s\n%s", untouched, after)
	}

	// Stored and returned verbatim: showing it as text is the page's job.
	code, body := rest(http.MethodGet, "/items", "")
	var items []models.Vulnerability
	must(json.Unmarshal([]byte(body), &items))
	if code != 200 || len(items) != 1 || items[0].Action != "<script>alert(1)</script>" || len(items[0].Sources) != 1 ||
		items[0].DueAt == nil || items[0].Machines[0].Name != "web-01" {
		t.Errorf("items: %d %s", code, body)
	}
	if code, body := rest(http.MethodGet, "/targets", ""); code != 200 || body != `[{"id":"web","counts":{"p0":0,"p1":1,"p2":0,"p3":0}}]` {
		t.Errorf("targets: %d %s", code, body)
	}
	if code, _ := rest(http.MethodGet, "/items?status=nope", ""); code != 400 {
		t.Errorf("unknown filter: %d", code)
	}

	var apiKey struct {
		Secret string `json:"secret"`
	}
	w := sendTo(r, http.MethodPost, "/api/v1/auth/api-keys", admin, `{"name":"k","scope":"write"}`)
	must(json.Unmarshal(w.Body.Bytes(), &apiKey))
	for name, h := range map[string]map[string]string{
		"viewer": viewer, "personal key": {"Authorization": "Bearer " + apiKey.Secret}, "Claude's token": {"Authorization": "Bearer " + writer},
	} {
		for _, path := range []string{"/summary", "/items", "/context", "/runs", "/targets"} {
			if w := sendTo(r, http.MethodGet, "/api/v1/security/watch"+path, h, ""); (w.Code != 401 && w.Code != 403) || strings.Contains(w.Body.String(), "web") {
				t.Errorf("%s reads %s: %d %s", name, path, w.Code, w.Body)
			}
		}
	}

	// The owner's decision and comment reach the application, which cannot
	// change them.
	if code, body := rest(http.MethodPut, "/items/1/decision", `{"reason":"Behind the VPN.","priority":"P2","review_on":null}`); code != 409 || !strings.Contains(body, "VULNWATCH_PRIORITY_CHANGED") {
		t.Errorf("stale priority: %d %s", code, body)
	}
	if code, body := rest(http.MethodPut, "/items/1/decision", `{"reason":"Behind the VPN.","priority":"P1","review_on":null}`); code != 200 || !strings.Contains(body, `"accepted":true`) {
		t.Fatalf("decision: %d %s", code, body)
	}
	if code, body := rest(http.MethodPut, "/items/1/comment", `{"comment":"Kept on purpose."}`); code != 200 || !strings.Contains(body, `"owner_comment":"Kept on purpose."`) {
		t.Fatalf("comment: %d %s", code, body)
	}
	for args, found := range map[string]bool{`{}`: false, `{"status":"open"}`: false, `{"status":"accepted"}`: true, `{"status":"all"}`: true} {
		text := call(reader, "list_vulnerabilities", args)
		if strings.Contains(text, `"total":1`) != found {
			t.Errorf("list %s: %s", args, text)
		}
		for _, want := range []string{`"reason":"Behind the VPN."`, `"accepted":true`, `"owner_comment":"Kept on purpose."`} {
			if found && !strings.Contains(text, want) {
				t.Errorf("list %s misses %s: %s", args, want, text)
			}
		}
	}
	// A pass cannot write them: the tool takes neither.
	for _, args := range []string{`{"id":1,"decision":null}`, `{"id":1,"owner_comment":""}`} {
		if text := call(writer, "upsert_vulnerability", args); strings.Contains(text, `"result":`) {
			t.Errorf("%s accepted: %s", args, text)
		}
	}
	if code, body := rest(http.MethodGet, "/runs", ""); code != 200 || !strings.Contains(body, `"verdict":"One P1."`) {
		t.Errorf("runs: %d %s", code, body)
	}
	if code, body := rest(http.MethodDelete, "/items/1/decision", ""); code != 200 || !strings.Contains(body, `"decision":null`) {
		t.Errorf("remove decision: %d %s", code, body)
	}
	for name, h := range map[string]map[string]string{"viewer": viewer, "personal key": {"Authorization": "Bearer " + apiKey.Secret}} {
		if w := sendTo(r, http.MethodDelete, "/api/v1/security/watch/items/1", h, ""); w.Code != 403 {
			t.Errorf("%s deletes: %d", name, w.Code)
		}
	}
	if code, body := rest(http.MethodDelete, "/items/1", ""); code != 204 {
		t.Errorf("delete: %d %s", code, body)
	}
	for _, path := range []string{"/items/1", "/items/nope"} {
		if code, body := rest(http.MethodDelete, path, ""); code != 404 || !strings.Contains(body, "VULNWATCH_ITEM_NOT_FOUND") {
			t.Errorf("delete %s: %d %s", path, code, body)
		}
	}

	u, err := db.GetUserByUsername(ctx, "remy")
	must(err)
	must(db.UpdateUserRole(ctx, u.ID, models.RoleViewer))
	if got := tools(writer); got != nil {
		t.Errorf("demoted: %v", got)
	}
	if text := call(writer, "upsert_vulnerability", item); !strings.Contains(text, "unknown tool") {
		t.Errorf("demoted writes: %s", text)
	}
}
