package api

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/serversupervisor/server/internal/auth"
	"github.com/serversupervisor/server/internal/cookies"
	"github.com/serversupervisor/server/internal/models"
)

// TestOAuthRights_EndToEnd connects an application through the real router, then
// changes its rights: the token it already holds sees its tools change.
func TestOAuthRights_EndToEnd(t *testing.T) {
	r, db, cfg := oauthRouter(t, true)
	ctx := context.Background()
	session := sessionFor(t, db, cfg, "remy", models.RoleAdmin)
	admin := map[string]string{"Authorization": "Bearer " + session, "Content-Type": "application/json"}
	u, err := db.GetUserByUsername(ctx, "remy")
	if err != nil {
		t.Fatal(err)
	}
	secret, _, _, err := auth.GenerateTOTPSecret("remy")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetUserTOTPSecret(ctx, u.ID, secret, "[]", true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.SetUserMCPAccess(ctx, u.ID, true); err != nil {
		t.Fatal(err)
	}
	code := func() string {
		c, err := totp.GenerateCode(secret, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	decode := func(body []byte, into any) {
		if err := json.Unmarshal(body, into); err != nil {
			t.Fatalf("%v: %s", err, body)
		}
	}

	const callback = "https://app.example/cb"
	var client struct {
		ID string `json:"client_id"`
	}
	decode(sendTo(r, http.MethodPost, "/oauth/register", map[string]string{"Content-Type": "application/json"}, `{"redirect_uris":["`+callback+`"]}`).Body.Bytes(), &client)
	const verifier = "a-verifier-of-at-least-forty-three-characters-long"
	sum := sha256.Sum256([]byte(verifier))
	w := sendTo(r, http.MethodGet, "/oauth/authorize?"+url.Values{
		"response_type": {"code"}, "client_id": {client.ID}, "redirect_uri": {callback}, "scope": {"inventory:read"}, "state": {"s"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}.Encode(), nil, "")
	consent, err := url.Parse(w.Header().Get("Location"))
	if err != nil || w.Code != 302 {
		t.Fatalf("authorize: %d %s", w.Code, w.Body)
	}
	var approved struct {
		To string `json:"redirect_to"`
	}
	decode(sendTo(r, http.MethodPost, "/api/v1/oauth/requests/"+consent.Query().Get("request")+"/approve", admin,
		`{"scopes":["inventory:read"],"code":"`+code()+`"}`).Body.Bytes(), &approved)
	back, err := url.Parse(approved.To)
	if err != nil {
		t.Fatal(err)
	}
	var tokens struct {
		Access string `json:"access_token"`
	}
	decode(sendTo(r, http.MethodPost, "/oauth/token", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, url.Values{
		"grant_type": {"authorization_code"}, "code": {back.Query().Get("code")}, "client_id": {client.ID},
		"redirect_uri": {callback}, "code_verifier": {verifier},
	}.Encode()).Body.Bytes(), &tokens)

	tools := func() []string {
		w := sendTo(r, http.MethodPost, "/mcp", map[string]string{
			"Authorization": "Bearer " + tokens.Access, "Content-Type": "application/json", "Accept": "application/json, text/event-stream",
		}, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)
		var out struct {
			Result struct {
				Tools []struct {
					Name string `json:"name"`
				} `json:"tools"`
			} `json:"result"`
		}
		decode(w.Body.Bytes(), &out)
		var names []string
		for _, tool := range out.Result.Tools {
			names = append(names, tool.Name)
		}
		return names
	}
	grant := func() models.OAuthGrant {
		var access models.OAuthAccess
		decode(sendTo(r, http.MethodGet, "/api/v1/oauth/grants", admin, "").Body.Bytes(), &access)
		if len(access.Grants) != 1 {
			t.Fatalf("accesses: %+v", access)
		}
		return access.Grants[0]
	}
	g := grant()
	path := "/api/v1/oauth/grants/" + g.ID + "/scopes"
	put := func(scopes, extra string) (int, string) {
		w := sendTo(r, http.MethodPut, path, admin, `{"scopes":`+scopes+`,"seen_scope":"`+grant().Scope+`"`+extra+`}`)
		return w.Code, w.Body.String()
	}

	before := tools()
	if !slices.Contains(before, "list_hosts") || slices.Contains(before, "list_alerts") {
		t.Fatalf("tools of the inventory: %v", before)
	}

	// Neither the application nor a personal key can change rights.
	var key struct {
		Secret string `json:"secret"`
	}
	decode(sendTo(r, http.MethodPost, "/api/v1/auth/api-keys", admin, `{"name":"k","scope":"write"}`).Body.Bytes(), &key)
	if !strings.HasPrefix(key.Secret, "ssk_") {
		t.Fatal("no personal key")
	}
	body := `{"scopes":["inventory:read","alerts:read"],"seen_scope":"` + g.Scope + `","code":"` + code() + `"}`
	for name, tc := range map[string]struct {
		headers map[string]string
		status  int
	}{
		"signed out":                 {nil, 401},
		"the application's token":    {map[string]string{"Authorization": "Bearer " + tokens.Access}, 401},
		"personal key":               {map[string]string{"Authorization": "Bearer " + key.Secret}, 403},
		"cookie without CSRF header": {map[string]string{"Cookie": cookies.AccessTokenName + "=" + session}, 403},
	} {
		if w := sendTo(r, http.MethodPut, path, tc.headers, body); w.Code != tc.status {
			t.Errorf("%s: %d %s, want %d", name, w.Code, w.Body, tc.status)
		}
	}
	if w := sendTo(r, http.MethodPut, path, admin, "not json"); w.Code != 400 {
		t.Errorf("unreadable body: %d", w.Code)
	}

	if status, body := put(`["inventory:read","alerts:read"]`, ""); status != 400 {
		t.Errorf("adding without a code: %d %s", status, body)
	}
	if status, body := put(`["inventory:read","alerts:read"]`, `,"code":"`+code()+`"`); status != 204 {
		t.Fatalf("adding: %d %s", status, body)
	}
	if after := tools(); !slices.Contains(after, "list_alerts") || !slices.Contains(after, "list_hosts") {
		t.Errorf("tools after the addition: %v", after)
	}
	if status, body := put(`["alerts:read"]`, ""); status != 204 {
		t.Fatalf("removing: %d %s", status, body)
	}
	if after := tools(); !slices.Equal(after, []string{"list_alerts"}) {
		t.Errorf("tools after the removal: %v", after)
	}

	// A security key check can be started from the access, as from a request.
	if w := sendTo(r, http.MethodPost, "/api/v1/oauth/grants/"+g.ID+"/webauthn", admin, ""); w.Code != 400 {
		t.Errorf("key check without a key: %d %s", w.Code, w.Body)
	}
}
