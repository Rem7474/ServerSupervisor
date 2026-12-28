package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	oauthsvc "github.com/serversupervisor/server/internal/services/oauth"
)

type mcpPull struct {
	ID         int64  `json:"id"`
	Repository string `json:"repository"`
	Number     int    `json:"number"`
	HeadSHA    string `json:"head_sha"`
	ToExamine  bool   `json:"to_examine"`
	LastCheck  *struct {
		Result       string `json:"result"`
		ChangedSince bool   `json:"changed_since"`
	} `json:"last_check"`
}

type mcpPulls struct {
	PullRequests []mcpPull `json:"pull_requests"`
	Total        int       `json:"total"`
	NextCursor   string    `json:"next_cursor"`
	NotUpToDate  []struct {
		Repository string `json:"repository"`
		Error      string `json:"error"`
	} `json:"repositories_not_up_to_date"`
}

// TestPullRequestsMCP_EndToEnd drives the real router through the daily pass of
// an MCP client, and checks that a hidden repository never shows.
func TestPullRequestsMCP_EndToEnd(t *testing.T) {
	r, db, cfg := oauthRouter(t, true)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	admin := map[string]string{"Authorization": "Bearer " + sessionFor(t, db, cfg, "remy", models.RoleAdmin)}
	sessionFor(t, db, cfg, "paul", models.RoleViewer)
	for _, name := range []string{"remy", "paul"} {
		u, err := db.GetUserByUsername(ctx, name)
		must(err)
		_, _, err = db.SetUserMCPAccess(ctx, u.ID, true)
		must(err)
	}

	// Two visible repositories, one of which fails to be read, and a hidden one.
	must(db.TrackGitRepository(ctx, nil, "octo", "app", false, true))
	must(db.TrackGitRepository(ctx, nil, "octo", "broken", false, true))
	must(db.TrackGitRepository(ctx, nil, "octo", "vault", true, false))
	repos := map[string]string{}
	list, err := db.ListGitRepositories(ctx)
	must(err)
	for _, repo := range list {
		repos[repo.FullName] = repo.ID
	}
	now := time.Now().UTC().Truncate(time.Second)
	row := func(number int, sha, body string, bot bool) database.GitPullRow {
		p := database.GitPullRow{Body: body}
		p.Number, p.Title, p.HeadSHA, p.Bot, p.Author = number, fmt.Sprintf("Bump thing %d", number), sha, bot, "dependabot"
		p.CreatedAt, p.UpdatedAt, p.UpdatesRead = now, now, models.GitUpdatesRead
		p.Updates = []models.GitDependencyUpdate{{Package: "vite", Ecosystem: "npm", FromVersion: "1", ToVersion: "2", Scope: "production"}}
		return p
	}
	// Long, with characters that take several once encoded.
	body := strings.Repeat("é<&😀", 12_000)
	save := func(repo string, open []database.GitPullRow, closed ...database.GitClosedPull) {
		t.Helper()
		must(db.SaveGitPulls(ctx, repos[repo], repo == "octo/vault", open, closed, now))
	}
	alert := func(repo, pkg string) {
		t.Helper()
		must(db.SaveGitAlerts(ctx, repos[repo], models.GitAlertsActive, []models.GitDependencyAlert{{
			Number: 1, Package: pkg, Severity: "high", Identifiers: []string{"CVE-2026-1"}, Summary: "bad " + pkg, CreatedAt: now,
		}}))
	}
	save("octo/app", []database.GitPullRow{row(1, "aaa", body, true), row(2, "bbb", "by hand", false)})
	save("octo/broken", nil)
	must(db.SetGitRepositoryError(ctx, repos["octo/broken"], models.GitReasonNotFound, now))
	save("octo/vault", []database.GitPullRow{row(7, "ccc", "hidden-body", true)})
	alert("octo/app", "vite")
	alert("octo/vault", "hidden-package")
	ids := map[int]int64{}
	rows, err := db.ListGitPulls(ctx, 0, false)
	must(err)
	for _, p := range rows {
		ids[p.Number] = p.ID
	}

	var seen strings.Builder // everything the client was answered
	rpc := func(token, method, params string) string {
		w := sendTo(r, http.MethodPost, "/mcp", map[string]string{
			"Authorization": "Bearer " + token, "Content-Type": "application/json", "Accept": "application/json, text/event-stream",
		}, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":%s}`, method, params))
		seen.WriteString(w.Body.String())
		return w.Body.String()
	}
	call := func(token, tool, args string) string {
		t.Helper()
		raw := rpc(token, "tools/call", fmt.Sprintf(`{"name":%q,"arguments":%s}`, tool, args))
		var out struct {
			Result struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		if json.Unmarshal([]byte(raw), &out) != nil || len(out.Result.Content) != 1 {
			return raw
		}
		return out.Result.Content[0].Text
	}
	pulls := func(token, args string) mcpPulls {
		t.Helper()
		text := call(token, "list_pull_requests", args)
		var out mcpPulls
		if err := json.Unmarshal([]byte(text), &out); err != nil {
			t.Fatalf("list_pull_requests: %s", text)
		}
		return out
	}
	numbers := func(p mcpPulls) []int {
		out := []int{}
		for _, v := range p.PullRequests {
			out = append(out, v.Number)
		}
		slices.Sort(out)
		return out
	}

	// --- Who gets which tools ------------------------------------------------

	claude := accessToken(t, db, cfg, "remy", nil)
	grant := func(scopes ...string) string {
		return accessToken(t, db, cfg, "remy", map[string]any{"scope": strings.Join(scopes, " ")})
	}
	reader := grant(oauthsvc.ScopeRepositories)
	earlier := grant(oauthsvc.ScopeInventory, oauthsvc.ScopeVulnRead, oauthsvc.ScopeVulnWrite)
	viewer := accessToken(t, db, cfg, "paul", nil)
	mine := []string{"get_pull_request", "list_dependency_alerts", "list_pull_requests", "record_pull_request_check"}
	for name, tc := range map[string]struct {
		token string
		want  []string
	}{
		"administrator":               {claude, mine},
		"repositories only":           {reader, mine[:3]},
		"repositories and watch read": {grant(oauthsvc.ScopeRepositories, oauthsvc.ScopeVulnRead), mine[:3]},
		"earlier authorization":       {earlier, []string{}},
		"non-administrator":           {viewer, []string{}},
	} {
		var out struct {
			Result struct {
				Tools []struct {
					Name string `json:"name"`
				} `json:"tools"`
			} `json:"result"`
		}
		must(json.Unmarshal([]byte(rpc(tc.token, "tools/list", `{}`)), &out))
		got := []string{}
		for _, tool := range out.Result.Tools {
			if slices.Contains(mine, tool.Name) {
				got = append(got, tool.Name)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	initialize := `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"c","version":"1"}}`
	if text := rpc(claude, "initialize", initialize); !strings.Contains(text, "examinations of pull requests") || !strings.Contains(text, "written by strangers") {
		t.Errorf("instructions of a writer: %s", text)
	}
	if text := rpc(reader, "initialize", initialize); !strings.Contains(text, "Everything is read-only") {
		t.Errorf("instructions of a reader: %s", text)
	}

	// --- The daily pass ------------------------------------------------------

	call(claude, "get_security_watch", `{}`)
	call(claude, "list_vulnerabilities", `{}`)
	todo := pulls(claude, `{"to_examine":true}`)
	if !slices.Equal(numbers(todo), []int{1}) || todo.Total != 1 || todo.PullRequests[0].HeadSHA != "aaa" || todo.PullRequests[0].LastCheck != nil {
		t.Fatalf("to examine: %+v", todo)
	}
	// What could not be read is said, so that a missing pull request is not
	// taken for nothing to do.
	if len(todo.NotUpToDate) != 1 || todo.NotUpToDate[0].Repository != "octo/broken" || todo.NotUpToDate[0].Error != "not_found" {
		t.Errorf("not up to date: %+v", todo.NotUpToDate)
	}
	if got := numbers(pulls(claude, `{}`)); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("all: %v", got)
	}
	page := pulls(claude, `{"limit":1}`)
	if next := pulls(claude, fmt.Sprintf(`{"limit":1,"cursor":%q}`, page.NextCursor)); page.Total != 2 || len(next.PullRequests) != 1 ||
		next.PullRequests[0].ID == page.PullRequests[0].ID || next.NextCursor != "" {
		t.Errorf("pages: %+v then %+v", page, next)
	}
	if got := pulls(claude, `{"repository":"OCTO/broken"}`); got.Total != 0 || len(got.NotUpToDate) != 1 {
		t.Errorf("by repository: %+v", got)
	}
	alerts := call(claude, "list_dependency_alerts", `{}`)
	for _, want := range []string{`"total":1`, `"package":"vite"`, `"alerts_state":"active"`, `"repository":"octo/broken","alerts_state":"unknown"`,
		`"html_url":"https://github.com/octo/app/security/dependabot/1"`} {
		if !strings.Contains(alerts, want) {
			t.Errorf("alerts miss %s: %s", want, alerts)
		}
	}

	var text strings.Builder
	for offset, pages := 0, 0; ; pages++ {
		raw := call(claude, "get_pull_request", fmt.Sprintf(`{"id":%d,"offset":%d}`, ids[1], offset))
		var out struct {
			Body       string `json:"body"`
			NextOffset int    `json:"next_offset"`
		}
		must(json.Unmarshal([]byte(raw), &out))
		if len([]rune(raw)) > 40_000 || pages > 20 {
			t.Fatalf("page %d holds %d characters", pages, len([]rune(raw)))
		}
		text.WriteString(out.Body)
		if out.NextOffset == 0 {
			break
		}
		offset = out.NextOffset
	}
	if text.String() != body {
		t.Error("the pages do not give the text back")
	}
	if got := call(claude, "get_pull_request", fmt.Sprintf(`{"id":%d,"offset":999999}`, ids[1])); !strings.Contains(got, "out of the text") {
		t.Errorf("offset: %s", got)
	}

	item := fmt.Sprintf(`{"identifiers":["CVE-2026-1"],"product":"Vite","priority":"P1","status":"open","pull_requests":[%d,%d]}`, ids[1], ids[1])
	if got := call(claude, "upsert_vulnerability", item); !strings.Contains(got, `"result":"created"`) {
		t.Fatalf("upsert: %s", got)
	}
	if got := call(claude, "upsert_vulnerability", item); !strings.Contains(got, `"result":"unchanged"`) {
		t.Errorf("replay: %s", got)
	}
	check := func(token string, id int64, sha, result, reason string) string {
		return call(token, "record_pull_request_check",
			fmt.Sprintf(`{"pull_request_id":%d,"head_sha":%q,"result":%q,"reason":%q}`, id, sha, result, reason))
	}
	for name, got := range map[string]string{
		"result":    check(claude, ids[1], "aaa", "safe", "x"),
		"no reason": check(claude, ids[1], "aaa", "fixes", "  "),
		"long":      check(claude, ids[1], "aaa", "fixes", strings.Repeat("é", 501)),
		"invisible": check(claude, ids[1], "aaa", "fixes", "a\u202eb"),
		"no commit": check(claude, ids[1], "", "fixes", "x"),
		"commit":    check(claude, ids[1], "zzz", "fixes", "x"),
		"read only": check(reader, ids[1], "aaa", "fixes", "x"),
	} {
		if strings.Contains(got, `"result":"recorded"`) {
			t.Errorf("%s accepted: %s", name, got)
		}
	}
	if got := check(claude, ids[1], "aaa", "fixes", strings.Repeat("é", 500)); !strings.Contains(got, `"result":"recorded"`) {
		t.Fatalf("check: %s", got)
	}
	if got := check(claude, ids[1], "aaa", "fixes", strings.Repeat("é", 500)); !strings.Contains(got, `"result":"unchanged"`) {
		t.Errorf("same check: %s", got)
	}
	var audits int
	var category, details string
	must(db.QueryRow(ctx, `SELECT count(*), max(category), max(details) FROM audit_logs WHERE action = 'vulnwatch_pr_check'`).
		Scan(&audits, &category, &details))
	if audits != 1 || category != "security" || !strings.Contains(details, `repository="octo/app"`) || !strings.Contains(details, `via="Claude"`) {
		t.Errorf("audit: %d %s %s", audits, category, details)
	}
	after := pulls(claude, `{}`)
	if len(pulls(claude, `{"to_examine":true}`).PullRequests) != 0 || after.PullRequests[0].LastCheck == nil && after.PullRequests[1].LastCheck == nil {
		t.Errorf("examined: %+v", after)
	}

	one := fmt.Sprintf(`{"id":%d}`, ids[1])
	if got := call(claude, "get_pull_request", one); !strings.Contains(got, `"product":"Vite"`) || !strings.Contains(got, `"result":"fixes"`) {
		t.Errorf("linked line and check: %s", got[:600])
	}
	if got := call(reader, "get_pull_request", one); strings.Contains(got, `"vulnerabilities"`) || strings.Contains(got, `"product":"Vite"`) {
		t.Errorf("watch lines without the right to read them: %s", got[:600])
	}
	if got := call(claude, "list_vulnerabilities", `{}`); !strings.Contains(got, `"pull_requests":[{"id":`) {
		t.Errorf("list with links: %s", got)
	}
	if got := call(earlier, "list_vulnerabilities", `{}`); strings.Contains(got, `"pull_requests"`) || strings.Contains(got, "octo/") {
		t.Errorf("links without the right to read repositories: %s", got)
	}
	if got := call(earlier, "upsert_vulnerability", `{"id":1,"pull_requests":[]}`); !strings.Contains(got, "needs the right to read the repositories") {
		t.Errorf("links set without the right: %s", got)
	}
	// Left out, the links stay.
	if got := call(earlier, "upsert_vulnerability", `{"id":1,"priority":"P0"}`); !strings.Contains(got, `"changed":["priority"]`) {
		t.Errorf("another change: %s", got)
	}

	// --- A new commit, then a closed pull request ----------------------------

	save("octo/app", []database.GitPullRow{row(1, "ddd", "new", true)})
	if got := check(claude, ids[1], "aaa", "fixes", "x"); !strings.Contains(got, "changed since it was read") {
		t.Errorf("earlier commit: %s", got)
	}
	again := pulls(claude, `{"to_examine":true}`)
	if !slices.Equal(numbers(again), []int{1}) || again.PullRequests[0].LastCheck == nil || !again.PullRequests[0].LastCheck.ChangedSince {
		t.Errorf("new commit: %+v", again)
	}

	// --- A hidden repository -------------------------------------------------

	hidden, unknown := ids[7], int64(987654)
	same := func(tool, format string) {
		t.Helper()
		a, b := call(claude, tool, fmt.Sprintf(format, hidden)), call(claude, tool, fmt.Sprintf(format, unknown))
		if strings.ReplaceAll(a, strconv.FormatInt(hidden, 10), "N") != strings.ReplaceAll(b, strconv.FormatInt(unknown, 10), "N") {
			t.Errorf("%s tells a hidden one from an unknown one:\n%s\n%s", tool, a, b)
		}
		if !strings.Contains(a, "pull request") || strings.Contains(a, `"result"`) {
			t.Errorf("%s answers for a hidden one: %s", tool, a)
		}
	}
	same("get_pull_request", `{"id":%d}`)
	same("record_pull_request_check", `{"pull_request_id":%d,"head_sha":"ccc","result":"fixes","reason":"x"}`)
	same("upsert_vulnerability", `{"id":1,"pull_requests":[%d]}`)
	for _, tool := range []string{"list_pull_requests", "list_dependency_alerts"} {
		a, b := call(claude, tool, `{"repository":"octo/vault"}`), call(claude, tool, `{"repository":"octo/nothing"}`)
		if a != b || !strings.Contains(a, "no repository of that name") {
			t.Errorf("%s by hidden name:\n%s\n%s", tool, a, b)
		}
	}
	call(claude, "get_security_watch", `{}`)
	for _, secret := range []string{"vault", "hidden-body", "hidden-package", "Bump thing 7"} {
		if strings.Contains(seen.String(), secret) {
			t.Errorf("an answer shows %q of the hidden repository", secret)
		}
	}

	// A link to a repository hidden since is neither shown nor removed.
	must(sqlErr(db.SetGitRepositoryVisibility(ctx, repos["octo/vault"], true)))
	if got := call(claude, "upsert_vulnerability", fmt.Sprintf(`{"id":1,"pull_requests":[%d,%d]}`, ids[1], hidden)); !strings.Contains(got, `"changed":["pull_requests"]`) {
		t.Fatalf("link both: %s", got)
	}
	must(sqlErr(db.SetGitRepositoryVisibility(ctx, repos["octo/vault"], false)))
	if got := call(claude, "list_vulnerabilities", `{}`); strings.Contains(got, "vault") {
		t.Errorf("hidden link listed: %s", got)
	}
	if got := call(claude, "upsert_vulnerability", `{"id":1,"pull_requests":[]}`); !strings.Contains(got, `"changed":["pull_requests"]`) {
		t.Errorf("remove the visible ones: %s", got)
	}
	if got := call(claude, "upsert_vulnerability", `{"id":1,"pull_requests":[]}`); !strings.Contains(got, `"result":"unchanged"`) {
		t.Errorf("a hidden link counted as a change: %s", got)
	}

	// --- The web interface ---------------------------------------------------

	get := func(path string, out any) {
		t.Helper()
		w := sendTo(r, http.MethodGet, "/api/v1"+path, admin, "")
		if w.Code != 200 {
			t.Fatalf("GET %s: %d %s", path, w.Code, w.Body)
		}
		must(json.Unmarshal(w.Body.Bytes(), out))
	}
	var items []models.Vulnerability
	get("/security/watch/items", &items)
	if len(items) != 1 || len(items[0].PullRequests) != 1 || items[0].PullRequests[0].Repository != "octo/vault" ||
		items[0].PullRequests[0].HTMLURL != "https://github.com/octo/vault/pull/7" {
		t.Errorf("the owner sees the hidden link: %+v", items)
	}
	var web []models.GitPullRequest
	get("/pull-requests/items", &web)
	for _, p := range web {
		switch p.Number {
		case 1:
			if p.Check == nil || !p.Check.Outdated || !p.ToExamine || p.Priority != "" {
				t.Errorf("changed one: %+v", p)
			}
		case 7:
			if p.ClaudeVisible || p.ToExamine || p.Priority != models.VulnP0 {
				t.Errorf("hidden one: %+v", p)
			}
		}
	}
	var detail models.GitPullRequestDetail
	get(fmt.Sprintf("/pull-requests/items/%d", hidden), &detail)
	if len(detail.Vulnerabilities) != 1 || detail.Vulnerabilities[0].Product != "Vite" {
		t.Errorf("linked lines: %+v", detail.Vulnerabilities)
	}
	// A closed line asks for nothing.
	call(claude, "upsert_vulnerability", `{"id":1,"status":"fixed","status_reason":"read today"}`)
	get(fmt.Sprintf("/pull-requests/items/%d", hidden), &detail)
	if detail.PullRequest.Priority != "" || len(detail.Vulnerabilities) != 1 {
		t.Errorf("closed line: %+v", detail)
	}

	waiting := func() int {
		t.Helper()
		var o models.GitOverview
		get("/pull-requests/overview", &o)
		return o.Waiting
	}
	if waiting() != 0 {
		t.Error("nothing waits yet")
	}
	_, err = db.Exec(ctx, `UPDATE git_pull_requests SET head_seen_at = now() - interval '3 days'`)
	must(err)
	if got := waiting(); got != 1 {
		t.Errorf("one waits for three days: %d", got)
	}
	// Reading the same commit again does not restart the wait; a new one does.
	save("octo/app", []database.GitPullRow{row(1, "ddd", "new", true)})
	if got := waiting(); got != 1 {
		t.Errorf("same commit: %d", got)
	}
	save("octo/app", []database.GitPullRow{row(1, "eee", "newer", true)})
	if got := waiting(); got != 0 {
		t.Errorf("new commit: %d", got)
	}
	_, err = db.Exec(ctx, `UPDATE git_pull_requests SET head_seen_at = now() - interval '3 days'`)
	must(err)
	_, err = db.Exec(ctx, `DELETE FROM git_pr_checks`)
	must(err)
	if got := waiting(); got != 0 {
		t.Errorf("without any examination there is no task to be late: %d", got)
	}

	save("octo/app", nil, database.GitClosedPull{Number: 1, State: "merged", ClosedAt: now})
	if got := check(claude, ids[1], "eee", "fixes", "x"); !strings.Contains(got, "no longer open") {
		t.Errorf("merged: %s", got)
	}
}

// sqlErr drops the "was found" answer of a write.
func sqlErr(_ bool, err error) error { return err }
