package proxmox

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/rfb/rfbtest"
)

// fakeRepo stubs the Repository; tests set only the fields they need.
type fakeRepo struct {
	link    *models.ProxmoxGuestLink
	created bool

	// Used by AllGuestNetworks tests only; nil/empty for every other test,
	// which preserves their existing nil-returning behavior below.
	nodes        []models.ProxmoxNode
	enabledConns []database.ProxmoxConnectionFull
	connByID     map[string]*models.ProxmoxConnection
	fwSnaps      []database.PVEFirewallSnapshot
	fwChanges    []database.PVEFirewallChange
	guestsByNode map[string][]models.ProxmoxGuest
	guestByID    map[string]*models.ProxmoxGuest
	nodeByID     map[string]*models.ProxmoxNode
	consoleCreds map[string][2]string // connID -> [username, password]

	audits []auditEntry
}

type auditEntry struct{ username, action, ip, details, status string }

func (f *fakeRepo) CreateAuditLog(_ context.Context, username, action, _, ip, details, status string) (int64, error) {
	f.audits = append(f.audits, auditEntry{username, action, ip, details, status})
	return 1, nil
}

func (f *fakeRepo) ListPVEFirewallSnapshots(context.Context, string) ([]database.PVEFirewallSnapshot, error) {
	return f.fwSnaps, nil
}
func (f *fakeRepo) ListPVEFirewallChanges(context.Context, string, int) ([]database.PVEFirewallChange, error) {
	return f.fwChanges, nil
}
func (f *fakeRepo) ListProxmoxConnections(context.Context) ([]models.ProxmoxConnection, error) {
	return nil, nil
}
func (f *fakeRepo) CreateProxmoxConnection(context.Context, models.ProxmoxConnectionRequest) (string, error) {
	f.created = true
	return "id", nil
}
func (f *fakeRepo) GetProxmoxConnectionByID(_ context.Context, id string) (*models.ProxmoxConnection, error) {
	if f.connByID != nil {
		return f.connByID[id], nil
	}
	return nil, nil
}
func (f *fakeRepo) UpdateProxmoxConnection(context.Context, string, models.ProxmoxConnectionRequest) error {
	return nil
}
func (f *fakeRepo) DeleteProxmoxConnection(context.Context, string) error { return nil }
func (f *fakeRepo) GetEnabledProxmoxConnections(context.Context) ([]database.ProxmoxConnectionFull, error) {
	return f.enabledConns, nil
}
func (f *fakeRepo) GetProxmoxTokenSecret(context.Context, string) (string, error) { return "", nil }
func (f *fakeRepo) GetProxmoxConsoleCredentials(_ context.Context, id string) (string, string, error) {
	if creds, ok := f.consoleCreds[id]; ok {
		return creds[0], creds[1], nil
	}
	return "", "", nil
}
func (f *fakeRepo) GetProxmoxSummary(context.Context) (models.ProxmoxSummary, error) {
	return models.ProxmoxSummary{}, nil
}
func (f *fakeRepo) ListProxmoxGuests(context.Context, string, string, string) ([]models.ProxmoxGuest, error) {
	return nil, nil
}
func (f *fakeRepo) ListProxmoxGuestsByNode(_ context.Context, connectionID, nodeName string) ([]models.ProxmoxGuest, error) {
	if f.guestsByNode != nil {
		return f.guestsByNode[connectionID+"|"+nodeName], nil
	}
	return nil, nil
}
func (f *fakeRepo) GetProxmoxGuestByID(_ context.Context, id string) (*models.ProxmoxGuest, error) {
	if g, ok := f.guestByID[id]; ok {
		return g, nil
	}
	return nil, errors.New("not found")
}
func (f *fakeRepo) GetProxmoxGuestMetricsSummary(context.Context, string, int, int) ([]models.ProxmoxNodeMetricsSummary, error) {
	return nil, nil
}
func (f *fakeRepo) ListProxmoxGuestLinks(context.Context, string) ([]models.ProxmoxGuestLink, error) {
	return nil, nil
}
func (f *fakeRepo) UpsertProxmoxGuestLink(_ context.Context, _, _, status, source string) (*models.ProxmoxGuestLink, error) {
	return &models.ProxmoxGuestLink{Status: status, MetricsSource: source}, nil
}
func (f *fakeRepo) GetProxmoxGuestLink(context.Context, string) (*models.ProxmoxGuestLink, error) {
	return f.link, nil
}
func (f *fakeRepo) UpdateProxmoxGuestLink(context.Context, string, *string, *string) (*models.ProxmoxGuestLink, error) {
	return f.link, nil
}
func (f *fakeRepo) DeleteProxmoxGuestLink(context.Context, string) error { return nil }
func (f *fakeRepo) GetProxmoxGuestLinkByGuest(context.Context, string) (*models.ProxmoxGuestLink, error) {
	return nil, nil
}
func (f *fakeRepo) GetProxmoxGuestLinkByHost(context.Context, string) (*models.ProxmoxGuestLink, error) {
	return nil, nil
}
func (f *fakeRepo) ListProxmoxLinkCandidates(context.Context, string) ([]models.ProxmoxGuest, error) {
	return nil, nil
}
func (f *fakeRepo) ListProxmoxNodes(context.Context) ([]models.ProxmoxNode, error) {
	return f.nodes, nil
}
func (f *fakeRepo) ListProxmoxNodesByConnection(context.Context, string) ([]models.ProxmoxNode, error) {
	return nil, nil
}
func (f *fakeRepo) GetProxmoxNode(_ context.Context, id string) (*models.ProxmoxNode, error) {
	if f.nodeByID != nil {
		if n, ok := f.nodeByID[id]; ok {
			return n, nil
		}
	}
	return nil, nil
}
func (f *fakeRepo) GetProxmoxNodeMetricsSummary(context.Context, int, int) ([]models.ProxmoxNodeMetricsSummary, error) {
	return nil, nil
}
func (f *fakeRepo) GetProxmoxNodeCPUTemperatureHistory(context.Context, string, int) ([]models.SystemMetrics, error) {
	return nil, nil
}
func (f *fakeRepo) GetProxmoxNodeFanRPMHistory(context.Context, string, int) ([]models.SystemMetrics, error) {
	return nil, nil
}
func (f *fakeRepo) ListProxmoxNodeCPUTempSourceCandidates(context.Context, string, string) ([]models.Host, error) {
	return nil, nil
}
func (f *fakeRepo) SetProxmoxNodeSensorSource(context.Context, string, string) error { return nil }
func (f *fakeRepo) BackfillProxmoxNodeSensorSources(context.Context) error           { return nil }
func (f *fakeRepo) GetHost(context.Context, string) (*models.Host, error)            { return nil, nil }
func (f *fakeRepo) ListProxmoxDisksByNode(context.Context, string, string) ([]models.ProxmoxDisk, error) {
	return nil, nil
}
func (f *fakeRepo) ListProxmoxDisksByHost(context.Context, string) ([]models.ProxmoxDisk, error) {
	return nil, nil
}
func (f *fakeRepo) ListProxmoxTasks(context.Context, string, int) ([]models.ProxmoxTask, error) {
	return nil, nil
}
func (f *fakeRepo) ListProxmoxTasksByNode(context.Context, string, string, int) ([]models.ProxmoxTask, error) {
	return nil, nil
}
func (f *fakeRepo) ListProxmoxBackupJobs(context.Context, string) ([]models.ProxmoxBackupJob, error) {
	return nil, nil
}
func (f *fakeRepo) ListProxmoxBackupRuns(context.Context, string) ([]models.ProxmoxBackupRun, error) {
	return nil, nil
}
func (f *fakeRepo) GetExposureByIPs(context.Context, []string, time.Time) (map[string]*models.HostExposure, error) {
	return nil, nil
}

func newSvc(repo Repository) *Service {
	return &Service{repo: repo, cfg: &config.Config{}, poller: nil}
}

func status(err error) int {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.HTTPStatus
	}
	return 0
}

func TestParseVMID(t *testing.T) {
	cases := map[string]int{"100": 100, "1": 1, "0": 0, "-5": 0, "abc": 0, "": 0, "12x": 0}
	for in, want := range cases {
		if got := parseVMID(in); got != want {
			t.Errorf("parseVMID(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestCreateConnection_RequiresSecret(t *testing.T) {
	repo := &fakeRepo{}
	_, err := newSvc(repo).CreateConnection(context.Background(), models.ProxmoxConnectionRequest{Name: "x"})
	if status(err) != 400 {
		t.Fatalf("missing token_secret should be 400, got %v", err)
	}
	if repo.created {
		t.Error("must not create the connection without a secret")
	}
}

func TestGetConnection_NotFound(t *testing.T) {
	// GetProxmoxConnectionByID returns (nil, nil) -> not found.
	if status(mustConnErr(newSvc(&fakeRepo{}).GetConnection(context.Background(), "x"))) != 404 {
		t.Error("missing connection should be 404")
	}
}

func TestUpdateLink_InvalidStatus(t *testing.T) {
	repo := &fakeRepo{link: &models.ProxmoxGuestLink{}}
	bad := "bogus"
	_, err := newSvc(repo).UpdateLink(context.Background(), "id", models.ProxmoxGuestLinkUpdate{Status: &bad}, Actor{})
	if status(err) != 400 {
		t.Fatalf("invalid status should be 400, got %v", err)
	}
}

func TestUpdateLink_NotFound(t *testing.T) {
	// GetProxmoxGuestLink returns nil -> not found.
	if status(mustLinkErr(newSvc(&fakeRepo{}).UpdateLink(context.Background(), "id", models.ProxmoxGuestLinkUpdate{}, Actor{}))) != 404 {
		t.Error("missing link should be 404")
	}
}

func TestNodeServiceAction_InvalidAction(t *testing.T) {
	_, err := newSvc(&fakeRepo{}).NodeServiceAction(context.Background(), "node", "pveproxy", "frobnicate", Actor{})
	if status(err) != 400 {
		t.Fatalf("invalid action should be 400, got %v", err)
	}
}

func TestGuestAction_InvalidAction(t *testing.T) {
	_, err := newSvc(&fakeRepo{}).GuestAction(context.Background(), "guest-1", "frobnicate", Actor{})
	if status(err) != 400 {
		t.Fatalf("invalid action should be 400, got %v", err)
	}
}

// stop (hard power-off, no ACPI shutdown) is deliberately excluded from the
// whitelist — see the "Proxmox integration" note in the root CLAUDE.md.
func TestGuestAction_ExcludesHardStop(t *testing.T) {
	_, err := newSvc(&fakeRepo{}).GuestAction(context.Background(), "guest-1", "stop", Actor{})
	if status(err) != 400 {
		t.Fatalf("hard stop must not be whitelisted, got %v", err)
	}
}

func TestGuestAction_GuestNotFound(t *testing.T) {
	// GetProxmoxGuestByID's fakeRepo stub always errors -> not found.
	_, err := newSvc(&fakeRepo{}).GuestAction(context.Background(), "missing", "start", Actor{})
	if status(err) != 404 {
		t.Fatalf("missing guest should be 404, got %v", err)
	}
}

func mustConnErr(_ *models.ProxmoxConnection, err error) error { return err }
func mustLinkErr(_ *models.ProxmoxGuestLink, err error) error  { return err }

func TestOpenGuestConsole_GuestNotFound(t *testing.T) {
	// GetProxmoxGuestByID's fakeRepo stub always errors -> not found.
	_, _, err := newSvc(&fakeRepo{}).OpenGuestConsole(context.Background(), "missing")
	if status(err) != 404 {
		t.Fatalf("missing guest should be 404, got %v", err)
	}
}

func TestOpenGuestConsole_RejectsQemu(t *testing.T) {
	repo := &fakeRepo{guestByID: map[string]*models.ProxmoxGuest{
		"g1": {ID: "g1", GuestType: "vm", ConnectionID: "c1", NodeName: "pve1", VMID: 100},
	}}
	_, _, err := newSvc(repo).OpenGuestConsole(context.Background(), "g1")
	if status(err) != 400 {
		t.Fatalf("qemu guest console should be 400 (termproxy is LXC-only), got %v", err)
	}
}

func TestOpenGuestConsole_MissingCredentials(t *testing.T) {
	repo := &fakeRepo{
		guestByID: map[string]*models.ProxmoxGuest{
			"g1": {ID: "g1", GuestType: "lxc", ConnectionID: "c1", NodeName: "pve1", VMID: 101},
		},
		enabledConns: []database.ProxmoxConnectionFull{{
			ProxmoxConnection: models.ProxmoxConnection{ID: "c1"},
			TokenSecret:       "secret",
		}},
		connByID: map[string]*models.ProxmoxConnection{
			"c1": {ID: "c1", APIURL: "https://pve.invalid:8006", TokenID: "user@pve!token"},
		},
		// consoleCreds intentionally left empty for c1.
	}
	_, _, err := newSvc(repo).OpenGuestConsole(context.Background(), "g1")
	if status(err) != 400 {
		t.Fatalf("missing console credentials should be 400, got %v", err)
	}
}

// fakePVEServer answers the two REST calls TestConnection can make: the
// plain API reachability check (GET /nodes) and, when console credentials
// are supplied, the login used to validate them (POST /access/ticket).
func fakePVEServer(t *testing.T, loginOK bool) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/nodes", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[]}`))
	})
	mux.HandleFunc("/access/ticket", func(w http.ResponseWriter, r *http.Request) {
		if !loginOK {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"data":null}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"ticket":"PVE:root@pam:X=="}}`))
	})
	return httptest.NewServer(mux)
}

func TestTestConnection_NoConsoleCredentials(t *testing.T) {
	srv := fakePVEServer(t, true)
	defer srv.Close()

	result := newSvc(&fakeRepo{}).TestConnection(srv.URL, "user@pve!token", "secret", false, "", "")
	if !result.Success {
		t.Fatalf("expected API test to succeed, got error %q", result.Error)
	}
	if result.ConsoleConfigured {
		t.Error("ConsoleConfigured should be false with no pve_username/pve_password")
	}
	if result.ConsoleOK {
		t.Error("ConsoleOK should be false when console isn't configured")
	}
}

func TestTestConnection_ConsoleCredentialsValid(t *testing.T) {
	srv := fakePVEServer(t, true)
	defer srv.Close()

	result := newSvc(&fakeRepo{}).TestConnection(srv.URL, "user@pve!token", "secret", false, "root@pam", "hunter2")
	if !result.Success {
		t.Fatalf("expected API test to succeed, got error %q", result.Error)
	}
	if !result.ConsoleConfigured || !result.ConsoleOK {
		t.Errorf("expected console configured+ok, got %+v", result)
	}
	if result.ConsoleError != "" {
		t.Errorf("ConsoleError should be empty on success, got %q", result.ConsoleError)
	}
}

func TestTestConnection_ConsoleCredentialsInvalid(t *testing.T) {
	srv := fakePVEServer(t, false)
	defer srv.Close()

	result := newSvc(&fakeRepo{}).TestConnection(srv.URL, "user@pve!token", "secret", false, "root@pam", "wrong")
	if !result.Success {
		t.Fatalf("expected API test to succeed (token auth unaffected by console login), got error %q", result.Error)
	}
	if !result.ConsoleConfigured {
		t.Error("ConsoleConfigured should be true when credentials are supplied")
	}
	if result.ConsoleOK {
		t.Error("ConsoleOK should be false when PVE login fails")
	}
	if result.ConsoleError == "" {
		t.Error("expected a ConsoleError message when PVE login fails")
	}
}

func TestTestConnection_APIFailure(t *testing.T) {
	result := newSvc(&fakeRepo{}).TestConnection("http://127.0.0.1:1", "user@pve!token", "secret", false, "", "")
	if result.Success {
		t.Error("expected API test to fail against an unreachable host")
	}
	if result.Error == "" {
		t.Error("expected an Error message on API failure")
	}
}

func TestTestConnectionByID_NotFound(t *testing.T) {
	_, err := newSvc(&fakeRepo{}).TestConnectionByID(context.Background(), "missing")
	if status(err) != 404 {
		t.Fatalf("missing connection should be 404, got %v", err)
	}
}

func TestCreateConnection_Success(t *testing.T) {
	repo := &fakeRepo{connByID: map[string]*models.ProxmoxConnection{
		"id": {ID: "id", Name: "x"}, // returned by GetProxmoxConnectionByID after the create
	}}
	req := models.ProxmoxConnectionRequest{Name: "x", APIURL: "https://pve.invalid:8006", TokenID: "t", TokenSecret: "s"}
	conn, err := newSvc(repo).CreateConnection(context.Background(), req)
	if err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	if !repo.created {
		t.Error("expected the repository Create call to have been made")
	}
	if conn == nil || conn.ID != "id" {
		t.Errorf("got conn = %+v, want ID %q (from fakeRepo.CreateProxmoxConnection)", conn, "id")
	}
}

func TestUpdateConnection_Success(t *testing.T) {
	repo := &fakeRepo{connByID: map[string]*models.ProxmoxConnection{
		"c1": {ID: "c1", Name: "old"},
	}}
	_, err := newSvc(repo).UpdateConnection(context.Background(), "c1", models.ProxmoxConnectionRequest{Name: "new"})
	if err != nil {
		t.Fatalf("UpdateConnection: %v", err)
	}
}

func TestUpdateConnection_NotFound(t *testing.T) {
	_, err := newSvc(&fakeRepo{}).UpdateConnection(context.Background(), "missing", models.ProxmoxConnectionRequest{})
	if status(err) != 404 {
		t.Fatalf("missing connection should be 404, got %v", err)
	}
}

func TestDeleteConnection(t *testing.T) {
	repo := &fakeRepo{connByID: map[string]*models.ProxmoxConnection{"c1": {ID: "c1"}}}
	if err := newSvc(repo).DeleteConnection(context.Background(), "c1"); err != nil {
		t.Fatalf("DeleteConnection: %v", err)
	}
}

// fakeConsoleServer simulates the three PVE calls OpenGuestConsole's
// underlying OpenLXCConsole needs (login, termproxy, vncwebsocket) — same
// fake shape as proxmoxclient/console_test.go and
// ws/proxmox_console_integration_test.go, reimplemented here since it's a
// different package and this test cares about the service-layer wiring
// (guest resolution -> secret/credential lookup -> client), not the client
// protocol itself.
func fakeConsoleServer(t *testing.T) *httptest.Server {
	t.Helper()
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	mux := http.NewServeMux()
	mux.HandleFunc("/access/ticket", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"ticket":"test-pve-ticket"}}`))
	})
	mux.HandleFunc("/nodes/pve1/lxc/101/termproxy", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"ticket":"PVEVNC:TERM==","port":31000,"user":"root@pam","upid":"UPID:.."}}`))
	})
	mux.HandleFunc("/nodes/pve1/lxc/101/vncwebsocket", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		if _, msg, err := conn.ReadMessage(); err != nil || string(msg) != "root@pam:PVEVNC:TERM==\n" {
			return
		}
		_ = conn.WriteMessage(websocket.TextMessage, []byte("OK"))
		<-r.Context().Done()
	})
	return httptest.NewServer(mux)
}

func TestOpenGuestConsole_Success(t *testing.T) {
	srv := fakeConsoleServer(t)
	defer srv.Close()

	repo := &fakeRepo{
		guestByID: map[string]*models.ProxmoxGuest{
			"g1": {ID: "g1", GuestType: "lxc", ConnectionID: "c1", NodeName: "pve1", VMID: 101},
		},
		enabledConns: []database.ProxmoxConnectionFull{{
			ProxmoxConnection: models.ProxmoxConnection{ID: "c1"},
			TokenSecret:       "secret",
		}},
		connByID: map[string]*models.ProxmoxConnection{
			"c1": {ID: "c1", APIURL: srv.URL, TokenID: "user@pve!token"},
		},
		consoleCreds: map[string][2]string{"c1": {"root@pam", "hunter2"}},
	}
	guest, session, err := newSvc(repo).OpenGuestConsole(context.Background(), "g1")
	if err != nil {
		t.Fatalf("OpenGuestConsole: %v", err)
	}
	if guest == nil || guest.ID != "g1" {
		t.Errorf("got guest = %+v", guest)
	}
	if session == nil {
		t.Fatal("expected a non-nil session")
	}
	_ = session.Close()
}

func TestOpenGuestConsole_BadGatewayOnPVEFailure(t *testing.T) {
	repo := &fakeRepo{
		guestByID: map[string]*models.ProxmoxGuest{
			"g1": {ID: "g1", GuestType: "lxc", ConnectionID: "c1", NodeName: "pve1", VMID: 101},
		},
		enabledConns: []database.ProxmoxConnectionFull{{
			ProxmoxConnection: models.ProxmoxConnection{ID: "c1"},
			TokenSecret:       "secret",
		}},
		connByID: map[string]*models.ProxmoxConnection{
			"c1": {ID: "c1", APIURL: "http://127.0.0.1:1", TokenID: "user@pve!token"},
		},
		consoleCreds: map[string][2]string{"c1": {"root@pam", "hunter2"}},
	}
	_, _, err := newSvc(repo).OpenGuestConsole(context.Background(), "g1")
	if status(err) != http.StatusBadGateway {
		t.Fatalf("PVE connection failure should be a 502 BadGateway, got %v", err)
	}
	if !strings.Contains(err.Error(), "pve login") {
		t.Errorf("expected the underlying pve login error to surface, got: %v", err)
	}
}

func TestTestConnectionByID_UsesStoredCredentials(t *testing.T) {
	srv := fakePVEServer(t, true)
	defer srv.Close()

	repo := &fakeRepo{
		connByID: map[string]*models.ProxmoxConnection{
			"c1": {ID: "c1", APIURL: srv.URL, TokenID: "user@pve!token"},
		},
		consoleCreds: map[string][2]string{"c1": {"root@pam", "hunter2"}},
	}
	result, err := newSvc(repo).TestConnectionByID(context.Background(), "c1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Success || !result.ConsoleConfigured || !result.ConsoleOK {
		t.Errorf("expected a fully successful test, got %+v", result)
	}
}

// vncRepo is a repository with one guest of the given type on connection c1,
// whose API URL is apiURL, with console credentials configured.
func vncRepo(guestType, apiURL string) *fakeRepo {
	return &fakeRepo{
		guestByID: map[string]*models.ProxmoxGuest{
			"g1": {ID: "g1", GuestType: guestType, ConnectionID: "c1", NodeName: "pve1", VMID: 100},
		},
		enabledConns: []database.ProxmoxConnectionFull{{
			ProxmoxConnection: models.ProxmoxConnection{ID: "c1"},
			TokenSecret:       "secret",
		}},
		connByID: map[string]*models.ProxmoxConnection{
			"c1": {ID: "c1", APIURL: apiURL, TokenID: "user@pve!token"},
		},
		consoleCreds: map[string][2]string{"c1": {"root@pam", "hunter2"}},
	}
}

func TestOpenGuestVNC_GuestNotFound(t *testing.T) {
	guest, _, err := newSvc(&fakeRepo{}).OpenGuestVNC(context.Background(), "missing")
	if status(err) != http.StatusNotFound || guest != nil {
		t.Fatalf("missing guest should be 404 with no guest, got %v / %+v", err, guest)
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.I18nKey != apperr.CodeProxmoxGuestNotFound {
		t.Errorf("err = %#v, want the PROXMOX_GUEST_NOT_FOUND catalog key", err)
	}
}

func TestOpenGuestVNC_RejectsLXC(t *testing.T) {
	guest, _, err := newSvc(vncRepo("lxc", "https://pve.invalid:8006")).OpenGuestVNC(context.Background(), "g1")
	if status(err) != http.StatusBadRequest {
		t.Fatalf("lxc guest VNC should be 400, got %v", err)
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.I18nKey != apperr.CodeProxmoxVNCQemuOnly {
		t.Errorf("err = %#v, want the PROXMOX_VNC_QEMU_ONLY catalog key", err)
	}
	if guest == nil || guest.ID != "g1" {
		t.Error("the resolved guest should still be returned so the caller can audit the attempt")
	}
}

func TestOpenGuestVNC_MissingCredentials(t *testing.T) {
	repo := vncRepo("vm", "https://pve.invalid:8006")
	repo.consoleCreds = nil
	_, _, err := newSvc(repo).OpenGuestVNC(context.Background(), "g1")
	if status(err) != http.StatusBadRequest {
		t.Fatalf("missing console credentials should be 400, got %v", err)
	}
}

func TestOpenGuestVNC_BadGatewayOnPVEFailure(t *testing.T) {
	_, _, err := newSvc(vncRepo("vm", "http://127.0.0.1:1")).OpenGuestVNC(context.Background(), "g1")
	if status(err) != http.StatusBadGateway {
		t.Fatalf("PVE connection failure should be a 502 BadGateway, got %v", err)
	}
}

func TestOpenGuestVNC_Success(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/access/ticket", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"ticket":"test-pve-ticket"}}`))
	})
	mux.HandleFunc("/nodes/pve1/qemu/100/vncproxy", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"ticket":"pw:PVEVNC:Q==","port":5900,"password":"pw"}}`))
	})
	mux.HandleFunc("/nodes/pve1/qemu/100/vncwebsocket", rfbtest.Handler("pw", "pw:PVEVNC:Q=="))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	guest, session, err := newSvc(vncRepo("vm", srv.URL)).OpenGuestVNC(context.Background(), "g1")
	if err != nil {
		t.Fatalf("OpenGuestVNC: %v", err)
	}
	defer func() { _ = session.Close() }()
	if guest.ID != "g1" || session == nil {
		t.Fatalf("got guest=%+v session=%v", guest, session)
	}
}

func TestOpenGuestConsole_RejectsQemuWithVNCHint(t *testing.T) {
	_, _, err := newSvc(vncRepo("vm", "https://pve.invalid:8006")).OpenGuestConsole(context.Background(), "g1")
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.I18nKey != apperr.CodeProxmoxConsoleQemuUnsupported {
		t.Fatalf("err = %#v, want the PROXMOX_CONSOLE_QEMU_UNSUPPORTED catalog key", err)
	}
}

func TestOpenGuestVNC_DisabledConnection(t *testing.T) {
	repo := vncRepo("vm", "https://pve.invalid:8006")
	repo.enabledConns = nil
	guest, _, err := newSvc(repo).OpenGuestVNC(context.Background(), "g1")
	if status(err) != http.StatusBadGateway || guest == nil {
		t.Fatalf("a disabled connection should be a 502 with the guest resolved, got %v / %+v", err, guest)
	}
}
