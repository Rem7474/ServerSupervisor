package proxmox

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/proxmoxclient"
	"github.com/serversupervisor/server/internal/safego"
)

// Repository is the data-access port. *database.DB satisfies it structurally
// (GetEnabledProxmoxConnections returns the database-package ProxmoxConnectionFull,
// which is why the database type appears here).
type Repository interface {
	ListProxmoxConnections(ctx context.Context) ([]models.ProxmoxConnection, error)
	CreateProxmoxConnection(ctx context.Context, req models.ProxmoxConnectionRequest) (string, error)
	GetProxmoxConnectionByID(ctx context.Context, id string) (*models.ProxmoxConnection, error)
	UpdateProxmoxConnection(ctx context.Context, id string, req models.ProxmoxConnectionRequest) error
	DeleteProxmoxConnection(ctx context.Context, id string) error
	GetEnabledProxmoxConnections(ctx context.Context) ([]database.ProxmoxConnectionFull, error)
	GetProxmoxTokenSecret(ctx context.Context, id string) (string, error)
	GetProxmoxConsoleCredentials(ctx context.Context, id string) (username, password string, err error)
	GetProxmoxSummary(ctx context.Context) (models.ProxmoxSummary, error)

	ListProxmoxGuests(ctx context.Context, connectionID, guestType, status string) ([]models.ProxmoxGuest, error)
	ListProxmoxGuestsByNode(ctx context.Context, connectionID, nodeName string) ([]models.ProxmoxGuest, error)
	GetProxmoxGuestByID(ctx context.Context, id string) (*models.ProxmoxGuest, error)
	GetProxmoxGuestMetricsSummary(ctx context.Context, guestID string, hours, bucketMinutes int) ([]models.ProxmoxNodeMetricsSummary, error)

	ListProxmoxGuestLinks(ctx context.Context, status string) ([]models.ProxmoxGuestLink, error)
	UpsertProxmoxGuestLink(ctx context.Context, guestID, hostID, status, metricsSource string) (*models.ProxmoxGuestLink, error)
	GetProxmoxGuestLink(ctx context.Context, id string) (*models.ProxmoxGuestLink, error)
	UpdateProxmoxGuestLink(ctx context.Context, id string, status, metricsSource *string) (*models.ProxmoxGuestLink, error)
	DeleteProxmoxGuestLink(ctx context.Context, id string) error
	GetProxmoxGuestLinkByGuest(ctx context.Context, guestID string) (*models.ProxmoxGuestLink, error)
	GetProxmoxGuestLinkByHost(ctx context.Context, hostID string) (*models.ProxmoxGuestLink, error)
	ListProxmoxLinkCandidates(ctx context.Context, hostID string) ([]models.ProxmoxGuest, error)

	ListProxmoxNodes(ctx context.Context) ([]models.ProxmoxNode, error)
	ListProxmoxNodesByConnection(ctx context.Context, connectionID string) ([]models.ProxmoxNode, error)
	GetProxmoxNode(ctx context.Context, id string) (*models.ProxmoxNode, error)
	GetProxmoxNodeMetricsSummary(ctx context.Context, hours, bucketMinutes int) ([]models.ProxmoxNodeMetricsSummary, error)
	GetProxmoxNodeCPUTemperatureHistory(ctx context.Context, nodeID string, hours int) ([]models.SystemMetrics, error)
	GetProxmoxNodeFanRPMHistory(ctx context.Context, nodeID string, hours int) ([]models.SystemMetrics, error)
	ListProxmoxNodeCPUTempSourceCandidates(ctx context.Context, connectionID, nodeName string) ([]models.Host, error)
	SetProxmoxNodeSensorSource(ctx context.Context, nodeID, hostID string) error
	BackfillProxmoxNodeSensorSources(ctx context.Context) error
	GetHost(ctx context.Context, id string) (*models.Host, error)

	ListProxmoxDisksByNode(ctx context.Context, connectionID, nodeName string) ([]models.ProxmoxDisk, error)
	ListProxmoxDisksByHost(ctx context.Context, hostID string) ([]models.ProxmoxDisk, error)

	ListProxmoxTasks(ctx context.Context, connectionID string, limit int) ([]models.ProxmoxTask, error)
	ListProxmoxTasksByNode(ctx context.Context, connectionID, nodeName string, limit int) ([]models.ProxmoxTask, error)
	ListProxmoxBackupJobs(ctx context.Context, connectionID string) ([]models.ProxmoxBackupJob, error)
	ListProxmoxBackupRuns(ctx context.Context, connectionID string) ([]models.ProxmoxBackupRun, error)

	ListPVEFirewallSnapshots(ctx context.Context, connID string) ([]database.PVEFirewallSnapshot, error)
	ListPVEFirewallChanges(ctx context.Context, connID string, limit int) ([]database.PVEFirewallChange, error)

	GetExposureByIPs(ctx context.Context, ips []string, since time.Time) (map[string]*models.HostExposure, error)

	CreateAuditLog(ctx context.Context, username, action, hostID, ipAddress, details, status string) (int64, error)
}

// Actor identifies who triggered a mutating use-case, for the audit trail.
type Actor struct {
	Username string
	ClientIP string
}

// audit records a Proxmox mutation in audit_logs. Best-effort, like every
// other service's audit write: a failed audit insert never fails the action.
func (s *Service) audit(ctx context.Context, actor Actor, action, details string, err error) {
	status := "success"
	if err != nil {
		status = "failed"
	}
	_, _ = s.repo.CreateAuditLog(ctx, actor.Username, action, "", actor.ClientIP, details, status)
}

// Service holds the Proxmox HTTP use-cases + owns the background poller.
type Service struct {
	repo   Repository
	cfg    *config.Config
	poller *Poller
	bus    *events.Bus
}

func NewService(db *database.DB, cfg *config.Config, bus *events.Bus) *Service {
	return &Service{repo: db, cfg: cfg, poller: NewPoller(db, cfg), bus: bus}
}

// ===== background poll =====

// PollAll refreshes all connections then wakes the dashboard subscribers (the
// dashboard renders Proxmox nodes/links). Nil-safe when no bus is wired.
func (s *Service) PollAll(ctx context.Context) {
	s.poller.PollAll(ctx)
	s.bus.Publish(events.TopicDashboard)
}

// TriggerPollByID launches an immediate poll of one enabled connection on the
// supplied (long-lived) ctx. Returns apperr.NotFound when the id is not enabled.
func (s *Service) TriggerPollByID(reqCtx, pollCtx context.Context, id string) error {
	conns, err := s.repo.GetEnabledProxmoxConnections(reqCtx)
	if err != nil {
		return err
	}
	for _, conn := range conns {
		if conn.ID == id {
			go func() {
				defer safego.Recover(pollCtx, "proxmox.TriggerPollByID")
				s.poller.PollOne(pollCtx, conn)
			}()
			return nil
		}
	}
	return apperr.NotFound("enabled connection not found")
}

// ===== connections CRUD =====

func (s *Service) ListConnections(ctx context.Context) ([]models.ProxmoxConnection, error) {
	return s.repo.ListProxmoxConnections(ctx)
}

func (s *Service) CreateConnection(ctx context.Context, req models.ProxmoxConnectionRequest) (*models.ProxmoxConnection, error) {
	if req.TokenSecret == "" {
		return nil, apperr.Validation("token_secret is required when creating a connection")
	}
	id, err := s.repo.CreateProxmoxConnection(ctx, req)
	if err != nil {
		return nil, err
	}
	conn, _ := s.repo.GetProxmoxConnectionByID(ctx, id)
	return conn, nil
}

func (s *Service) GetConnection(ctx context.Context, id string) (*models.ProxmoxConnection, error) {
	conn, err := s.repo.GetProxmoxConnectionByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if conn == nil {
		return nil, apperr.NotFound("connection not found")
	}
	return conn, nil
}

func (s *Service) UpdateConnection(ctx context.Context, id string, req models.ProxmoxConnectionRequest) (*models.ProxmoxConnection, error) {
	if _, err := s.GetConnection(ctx, id); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateProxmoxConnection(ctx, id, req); err != nil {
		return nil, err
	}
	conn, _ := s.repo.GetProxmoxConnectionByID(ctx, id)
	return conn, nil
}

func (s *Service) DeleteConnection(ctx context.Context, id string) error {
	if _, err := s.GetConnection(ctx, id); err != nil {
		return err
	}
	return s.repo.DeleteProxmoxConnection(ctx, id)
}

// TestConnection tests ad-hoc credentials (no persistence). When
// pveUsername/pvePassword are both set, it additionally verifies the PVE
// login used to open a console (see proxmoxclient.Client.login) — this only
// proves the credentials are valid, not that the account has the VM.Console
// privilege on a given guest, which can only be checked by actually opening
// a console.
func (s *Service) TestConnection(apiURL, tokenID, secret string, insecure bool, pveUsername, pvePassword string) models.ProxmoxTestResult {
	result := models.ProxmoxTestResult{ConsoleConfigured: pveUsername != "" && pvePassword != ""}
	client := proxmoxclient.New(apiURL, tokenID, secret, insecure)
	if err := client.TestConnection(); err != nil {
		result.Error = err.Error()
		return result
	}
	result.Success = true
	if result.ConsoleConfigured {
		if err := client.TestLogin(pveUsername, pvePassword); err != nil {
			result.ConsoleError = err.Error()
		} else {
			result.ConsoleOK = true
		}
	}
	return result
}

// TestConnectionByID tests a stored connection using its stored secret and
// console credentials (if configured).
func (s *Service) TestConnectionByID(ctx context.Context, id string) (models.ProxmoxTestResult, error) {
	conn, err := s.repo.GetProxmoxConnectionByID(ctx, id)
	if err != nil || conn == nil {
		return models.ProxmoxTestResult{}, apperr.NotFound("connection not found")
	}
	secret, err := s.repo.GetProxmoxTokenSecret(ctx, id)
	if err != nil {
		return models.ProxmoxTestResult{}, err
	}
	pveUsername, pvePassword, err := s.repo.GetProxmoxConsoleCredentials(ctx, id)
	if err != nil {
		return models.ProxmoxTestResult{}, err
	}
	return s.TestConnection(conn.APIURL, conn.TokenID, secret, conn.InsecureSkipVerify, pveUsername, pvePassword), nil
}

// ===== summary / guests =====

func (s *Service) Summary(ctx context.Context) (models.ProxmoxSummary, error) {
	return s.repo.GetProxmoxSummary(ctx)
}

func (s *Service) ListGuests(ctx context.Context, connectionID, guestType, status string) ([]models.ProxmoxGuest, error) {
	return s.repo.ListProxmoxGuests(ctx, connectionID, guestType, status)
}

func (s *Service) GuestMetricsSummary(ctx context.Context, guestID string, hours, bucketMinutes int) ([]models.ProxmoxNodeMetricsSummary, error) {
	summary, err := s.repo.GetProxmoxGuestMetricsSummary(ctx, guestID, hours, bucketMinutes)
	if err != nil {
		return nil, err
	}
	if summary == nil {
		summary = []models.ProxmoxNodeMetricsSummary{}
	}
	return summary, nil
}

// ===== guest ↔ host links =====

func (s *Service) ListLinks(ctx context.Context, status string) ([]models.ProxmoxGuestLink, error) {
	return s.repo.ListProxmoxGuestLinks(ctx, status)
}

func (s *Service) CreateLink(ctx context.Context, req models.ProxmoxGuestLinkRequest, actor Actor) (*models.ProxmoxGuestLink, error) {
	if req.Status == "" {
		req.Status = "confirmed"
	}
	if req.MetricsSource == "" {
		req.MetricsSource = "auto"
	}
	link, err := s.repo.UpsertProxmoxGuestLink(ctx, req.GuestID, req.HostID, req.Status, req.MetricsSource)
	if err == nil {
		s.publishLink(req.HostID)
	}
	s.audit(ctx, actor, "proxmox_link_create", fmt.Sprintf("guest=%s host=%s status=%s", req.GuestID, req.HostID, req.Status), err)
	return link, err
}

// publishLink wakes the dashboard + the affected host-detail subscribers after a
// guest↔host link change (both views render the link). Nil-safe.
func (s *Service) publishLink(hostID string) {
	s.bus.Publish(events.TopicDashboard)
	if hostID != "" {
		s.bus.Publish(events.HostTopic(hostID))
	}
}

func (s *Service) GetLink(ctx context.Context, id string) (*models.ProxmoxGuestLink, error) {
	link, err := s.repo.GetProxmoxGuestLink(ctx, id)
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, apperr.NotFound("link not found")
	}
	return link, nil
}

func (s *Service) UpdateLink(ctx context.Context, id string, req models.ProxmoxGuestLinkUpdate, actor Actor) (*models.ProxmoxGuestLink, error) {
	if _, err := s.GetLink(ctx, id); err != nil {
		return nil, err
	}
	validStatuses := map[string]bool{"suggested": true, "confirmed": true, "ignored": true}
	validMetricsSources := map[string]bool{"auto": true, "agent": true, "proxmox": true}
	if req.Status != nil && !validStatuses[*req.Status] {
		return nil, apperr.Validation("invalid status: must be suggested, confirmed or ignored").I18n(apperr.CodeProxmoxLinkStatusInvalid, nil)
	}
	if req.MetricsSource != nil && !validMetricsSources[*req.MetricsSource] {
		return nil, apperr.Validation("invalid metrics_source: must be auto, agent or proxmox").I18n(apperr.CodeProxmoxMetricsSourceInvalid, nil)
	}
	link, err := s.repo.UpdateProxmoxGuestLink(ctx, id, req.Status, req.MetricsSource)
	if err == nil && link != nil {
		s.publishLink(link.HostID)
	}
	s.audit(ctx, actor, "proxmox_link_update", "link="+id, err)
	return link, err
}

func (s *Service) DeleteLink(ctx context.Context, id string, actor Actor) error {
	link, err := s.GetLink(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteProxmoxGuestLink(ctx, id); err != nil {
		s.audit(ctx, actor, "proxmox_link_delete", "link="+id, err)
		return err
	}
	s.audit(ctx, actor, "proxmox_link_delete", fmt.Sprintf("link=%s host=%s", id, link.HostID), nil)
	s.publishLink(link.HostID)
	return nil
}

func (s *Service) LinkByGuest(ctx context.Context, guestID string) (*models.ProxmoxGuestLink, error) {
	return s.repo.GetProxmoxGuestLinkByGuest(ctx, guestID)
}

func (s *Service) LinkByHost(ctx context.Context, hostID string) (*models.ProxmoxGuestLink, error) {
	return s.repo.GetProxmoxGuestLinkByHost(ctx, hostID)
}

func (s *Service) LinkCandidates(ctx context.Context, hostID string) ([]models.ProxmoxGuest, error) {
	return s.repo.ListProxmoxLinkCandidates(ctx, hostID)
}

func (s *Service) HostProxmoxDisks(ctx context.Context, hostID string) ([]models.ProxmoxDisk, error) {
	return s.repo.ListProxmoxDisksByHost(ctx, hostID)
}

// ===== nodes (stored read models) =====

func (s *Service) ListNodes(ctx context.Context, connectionID string) ([]models.ProxmoxNode, error) {
	_ = s.repo.BackfillProxmoxNodeSensorSources(ctx)
	if connectionID != "" {
		return s.repo.ListProxmoxNodesByConnection(ctx, connectionID)
	}
	return s.repo.ListProxmoxNodes(ctx)
}

func (s *Service) GetNode(ctx context.Context, id string) (*models.ProxmoxNode, error) {
	_ = s.repo.BackfillProxmoxNodeSensorSources(ctx)
	return s.node(ctx, id)
}

// node fetches a node or returns apperr.NotFound (shared by the live-proxy paths).
func (s *Service) node(ctx context.Context, id string) (*models.ProxmoxNode, error) {
	node, err := s.repo.GetProxmoxNode(ctx, id)
	if err != nil {
		return nil, err
	}
	if node == nil {
		return nil, apperr.NotFound("node not found")
	}
	return node, nil
}

func (s *Service) NodeMetricsSummary(ctx context.Context, hours, bucketMinutes int) ([]models.ProxmoxNodeMetricsSummary, error) {
	summary, err := s.repo.GetProxmoxNodeMetricsSummary(ctx, hours, bucketMinutes)
	if err != nil {
		return nil, err
	}
	if summary == nil {
		summary = []models.ProxmoxNodeMetricsSummary{}
	}
	return summary, nil
}

func (s *Service) NodeCPUTemperatureHistory(ctx context.Context, nodeID string, hours int) ([]models.SystemMetrics, error) {
	_ = s.repo.BackfillProxmoxNodeSensorSources(ctx)
	h, err := s.repo.GetProxmoxNodeCPUTemperatureHistory(ctx, nodeID, hours)
	if err != nil {
		return nil, err
	}
	return nonNilMetrics(h), nil
}

func (s *Service) NodeFanRPMHistory(ctx context.Context, nodeID string, hours int) ([]models.SystemMetrics, error) {
	_ = s.repo.BackfillProxmoxNodeSensorSources(ctx)
	h, err := s.repo.GetProxmoxNodeFanRPMHistory(ctx, nodeID, hours)
	if err != nil {
		return nil, err
	}
	return nonNilMetrics(h), nil
}

func (s *Service) NodeSensorSourceCandidates(ctx context.Context, nodeID string) ([]models.Host, error) {
	node, err := s.node(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	hosts, err := s.repo.ListProxmoxNodeCPUTempSourceCandidates(ctx, node.ConnectionID, node.NodeName)
	if err != nil {
		return nil, err
	}
	if hosts == nil {
		hosts = []models.Host{}
	}
	return hosts, nil
}

func (s *Service) UpdateNodeSensorSource(ctx context.Context, nodeID, hostID string) (*models.ProxmoxNode, error) {
	if _, err := s.node(ctx, nodeID); err != nil {
		return nil, err
	}
	if hostID != "" {
		host, err := s.repo.GetHost(ctx, hostID)
		if err != nil || host == nil {
			return nil, apperr.Validation("invalid host_id")
		}
	}
	if err := s.repo.SetProxmoxNodeSensorSource(ctx, nodeID, hostID); err != nil {
		return nil, err
	}
	return s.repo.GetProxmoxNode(ctx, nodeID)
}

func (s *Service) NodeDisks(ctx context.Context, nodeID string) ([]models.ProxmoxDisk, error) {
	node, err := s.node(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListProxmoxDisksByNode(ctx, node.ConnectionID, node.NodeName)
}

// ===== tasks / backups =====

func (s *Service) ListTasks(ctx context.Context, connectionID string, limit int) ([]models.ProxmoxTask, error) {
	return s.repo.ListProxmoxTasks(ctx, connectionID, limit)
}

func (s *Service) ListNodeTasks(ctx context.Context, nodeID string, limit int) ([]models.ProxmoxTask, error) {
	node, err := s.node(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListProxmoxTasksByNode(ctx, node.ConnectionID, node.NodeName, limit)
}

func (s *Service) ListBackupJobs(ctx context.Context, connectionID string) ([]models.ProxmoxBackupJob, error) {
	return s.repo.ListProxmoxBackupJobs(ctx, connectionID)
}

func (s *Service) ListBackupRuns(ctx context.Context, connectionID string) ([]models.ProxmoxBackupRun, error) {
	return s.repo.ListProxmoxBackupRuns(ctx, connectionID)
}

// ===== live PVE proxy =====

// resolveSecret returns the token secret + connection for a connection id.
func (s *Service) resolveSecret(ctx context.Context, connectionID string) (string, *models.ProxmoxConnection, error) {
	conns, err := s.repo.GetEnabledProxmoxConnections(ctx)
	if err != nil {
		return "", nil, err
	}
	var secret string
	for _, co := range conns {
		if co.ID == connectionID {
			secret = co.TokenSecret
			break
		}
	}
	if secret == "" {
		return "", nil, apperr.BadGateway("connection not found or disabled").I18n(apperr.CodeProxmoxConnectionGone, nil)
	}
	conn, err := s.repo.GetProxmoxConnectionByID(ctx, connectionID)
	if err != nil || conn == nil {
		return "", nil, apperr.BadGateway("failed to load connection")
	}
	return secret, conn, nil
}

// nodeClient resolves a node id to (node, PVE client) or an apperr.
func (s *Service) nodeClient(ctx context.Context, nodeID string) (*models.ProxmoxNode, *proxmoxclient.Client, error) {
	node, err := s.node(ctx, nodeID)
	if err != nil {
		return nil, nil, err
	}
	secret, conn, err := s.resolveSecret(ctx, node.ConnectionID)
	if err != nil {
		return nil, nil, err
	}
	return node, proxmoxclient.New(conn.APIURL, conn.TokenID, secret, conn.InsecureSkipVerify), nil
}

func (s *Service) NodeStatus(ctx context.Context, nodeID string) (any, error) {
	node, client, err := s.nodeClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	status, err := client.GetNodeStatus(node.NodeName)
	if err != nil {
		return nil, apperr.BadGateway(err.Error())
	}
	return status, nil
}

func (s *Service) NodeRRD(ctx context.Context, nodeID, timeframe string) (any, error) {
	node, client, err := s.nodeClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	points, err := client.GetNodeRRDData(node.NodeName, timeframe)
	if err != nil {
		return nil, apperr.BadGateway(err.Error())
	}
	return points, nil
}

func (s *Service) NodeServices(ctx context.Context, nodeID string) (any, error) {
	node, client, err := s.nodeClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	services, err := client.GetNodeServices(node.NodeName)
	if err != nil {
		return nil, apperr.BadGateway(err.Error())
	}
	return services, nil
}

func (s *Service) TaskLog(ctx context.Context, nodeID, upid string) (models.ProxmoxTaskLog, error) {
	node, client, err := s.nodeClient(ctx, nodeID)
	if err != nil {
		return models.ProxmoxTaskLog{}, err
	}
	lines, total, err := client.GetNodeTaskLog(node.NodeName, upid)
	if err != nil {
		return models.ProxmoxTaskLog{}, apperr.BadGateway(err.Error())
	}

	out := models.ProxmoxTaskLog{
		Lines:     make([]models.ProxmoxTaskLogLine, 0, len(lines)),
		Total:     total,
		Truncated: total > len(lines),
	}
	for _, l := range lines {
		out.Lines = append(out.Lines, models.ProxmoxTaskLogLine{N: l.N, T: l.T})
	}

	// A task whose status can't be read still returns its log — the console is
	// more useful with an unknown lifecycle than not at all. Finished stays
	// false, so the caller keeps polling rather than declaring a live task done.
	if st, err := client.GetNodeTaskStatus(node.NodeName, upid); err == nil {
		out.Status = st.Status
		out.ExitStatus = st.ExitStatus
		out.Finished = st.Finished()
	}
	return out, nil
}

func (s *Service) NodeSyslog(ctx context.Context, nodeID string, limit int, service, search string) ([]proxmoxclient.PVESyslogLine, error) {
	node, client, err := s.nodeClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	lines, err := client.GetNodeSyslog(node.NodeName, limit, service)
	if err != nil {
		return nil, apperr.BadGateway(err.Error())
	}
	if search != "" {
		needle := strings.ToLower(search)
		filtered := make([]proxmoxclient.PVESyslogLine, 0, len(lines))
		for _, line := range lines {
			haystack := strings.ToLower(strings.Join([]string{line.T, line.Msg, line.Tag, line.Level, line.Node, line.PID}, " "))
			if strings.Contains(haystack, needle) {
				filtered = append(filtered, line)
			}
		}
		lines = filtered
	}
	return lines, nil
}

func (s *Service) RefreshNodeApt(ctx context.Context, nodeID string, actor Actor) (string, error) {
	node, client, err := s.nodeClient(ctx, nodeID)
	if err != nil {
		return "", err
	}
	upid, err := client.TriggerNodeAptUpdate(node.NodeName)
	if err != nil {
		err = apperr.BadGateway(err.Error())
		s.audit(ctx, actor, "proxmox_node_apt_refresh", "node="+node.NodeName, err)
		return "", err
	}
	s.audit(ctx, actor, "proxmox_node_apt_refresh", "node="+node.NodeName+" upid="+upid, nil)
	return upid, nil
}

func (s *Service) NodeGuestNetworks(ctx context.Context, nodeID string) (map[int][]proxmoxclient.GuestNetworkIface, error) {
	node, client, err := s.nodeClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	guests, err := s.repo.ListProxmoxGuestsByNode(ctx, node.ConnectionID, node.NodeName)
	if err != nil {
		return nil, err
	}
	return fetchGuestNetworksForNode(ctx, client, node, guests), nil
}

// guestPrimaryIPs picks one IP per guest out of a vmid → interfaces map —
// the first non-link-local (fe80), non-empty address across a guest's
// interfaces, in PVE's own reported order. This mirrors the primary-IP
// selection ProxmoxNodeGuestsTab.vue's IP column already does client-side
// (guestPrimaryIp): the rest of the app already treats "this guest's IP" as
// one address, not a set, so exposure correlation matches that instead of
// inventing a second, wider notion of "guest IP" nothing else uses.
func guestPrimaryIPs(networks map[int][]proxmoxclient.GuestNetworkIface) map[int]string {
	result := make(map[int]string, len(networks))
	for vmid, ifaces := range networks {
	iface:
		for _, iface := range ifaces {
			for _, cidr := range iface.IPs {
				ip := strings.SplitN(cidr, "/", 2)[0]
				if ip == "" || strings.HasPrefix(ip, "fe80") {
					continue
				}
				result[vmid] = ip
				break iface
			}
		}
	}
	return result
}

// NodeGuestExposure answers, for every guest on a node, which NPM domains
// route to it — the same IP-matched correlation GetHostExposure gives a
// ServerSupervisor host, but keyed by a guest's own live primary IP (fetched
// the same way NodeGuestNetworks does) rather than a persisted
// hosts.ip_address, since proxmox_guests has no IP column. A guest with no
// resolvable IP, or whose IP matches no NPM proxy host, is simply absent
// from the result.
func (s *Service) NodeGuestExposure(ctx context.Context, nodeID string, period time.Duration) (map[int]*models.HostExposure, error) {
	networks, err := s.NodeGuestNetworks(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	vmidIP := guestPrimaryIPs(networks)
	if len(vmidIP) == 0 {
		return map[int]*models.HostExposure{}, nil
	}

	ipSet := map[string]struct{}{}
	for _, ip := range vmidIP {
		ipSet[ip] = struct{}{}
	}
	ips := make([]string, 0, len(ipSet))
	for ip := range ipSet {
		ips = append(ips, ip)
	}

	since := time.Now().Add(-period)
	byIP, err := s.repo.GetExposureByIPs(ctx, ips, since)
	if err != nil {
		return nil, err
	}

	result := make(map[int]*models.HostExposure, len(vmidIP))
	for vmid, ip := range vmidIP {
		if exp, ok := byIP[ip]; ok && len(exp.Domains) > 0 {
			result[vmid] = exp
		}
	}
	return result, nil
}

// GuestExposure is the single-guest counterpart of NodeGuestExposure — same
// IP-matched NPM correlation, but resolved for one guest by DB ID rather than
// batched across a whole node. Used by the guest detail page, which (unlike
// the node guest list) doesn't necessarily know the guest's node UUID up
// front — only its own connection_id/node_name, carried on the guest row
// itself. Unlike NodeGuestExposure, this always returns the guest's IP (once
// known) even with zero domain matches, so the caller can still show "this
// guest's IP is X" — mirrors GetHostExposure, which does the same.
func (s *Service) GuestExposure(ctx context.Context, guestID string, period time.Duration) (*models.HostExposure, error) {
	guest, err := s.repo.GetProxmoxGuestByID(ctx, guestID)
	if err != nil {
		return nil, err
	}
	since := time.Now().Add(-period)
	result := &models.HostExposure{Since: since, Domains: []models.HostExposedDomain{}}

	nodes, err := s.repo.ListProxmoxNodesByConnection(ctx, guest.ConnectionID)
	if err != nil {
		return nil, err
	}
	var node *models.ProxmoxNode
	for i := range nodes {
		if nodes[i].NodeName == guest.NodeName {
			node = &nodes[i]
			break
		}
	}
	if node == nil {
		return result, nil
	}

	secret, conn, err := s.resolveSecret(ctx, node.ConnectionID)
	if err != nil {
		return nil, err
	}
	client := proxmoxclient.New(conn.APIURL, conn.TokenID, secret, conn.InsecureSkipVerify)
	networks := fetchGuestNetworksForNode(ctx, client, node, []models.ProxmoxGuest{*guest})
	ip := guestPrimaryIPs(networks)[guest.VMID]
	if ip == "" {
		return result, nil
	}
	result.IPAddress = ip

	byIP, err := s.repo.GetExposureByIPs(ctx, []string{ip}, since)
	if err != nil {
		return nil, err
	}
	if exp, ok := byIP[ip]; ok {
		return exp, nil
	}
	return result, nil
}

// fetchGuestNetworksForNode fans out one goroutine per guest on a single
// node. A running guest is queried live (QEMU guest agent for VMs, the LXC
// interfaces API for containers); if that yields nothing — agent not
// installed/running, or the guest is stopped — it falls back to the
// guest's persisted config ("netN"'s ip= for LXC, cloud-init's
// "ipconfigN" for VMs), which only ever exposes a *statically* assigned
// address (see proxmoxclient.ParseStaticConfigIPs). A guest with neither is
// silently omitted from the result rather than surfaced as an error — this
// mirrors PVE's own behavior when nothing is reachable.
func fetchGuestNetworksForNode(ctx context.Context, client *proxmoxclient.Client, node *models.ProxmoxNode, guests []models.ProxmoxGuest) map[int][]proxmoxclient.GuestNetworkIface {
	result := make(map[int][]proxmoxclient.GuestNetworkIface)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, g := range guests {
		wg.Add(1)
		go func(guest models.ProxmoxGuest) {
			defer wg.Done()
			defer safego.Recover(ctx, "proxmox.fetchGuestNetworksForNode")
			var ifaces []proxmoxclient.GuestNetworkIface
			if guest.Status == "running" {
				var ferr error
				if guest.GuestType == "vm" {
					ifaces, ferr = client.GetVMNetworkInterfaces(node.NodeName, guest.VMID)
				} else {
					ifaces, ferr = client.GetLXCInterfaces(node.NodeName, guest.VMID)
				}
				if ferr != nil {
					ifaces = nil
				}
			}
			if len(ifaces) == 0 {
				var cfg map[string]any
				var cerr error
				if guest.GuestType == "vm" {
					cfg, cerr = client.GetVMConfig(node.NodeName, guest.VMID)
				} else {
					cfg, cerr = client.GetLXCConfig(node.NodeName, guest.VMID)
				}
				if cerr == nil {
					ifaces = proxmoxclient.ParseStaticConfigIPs(cfg)
				}
			}
			if len(ifaces) == 0 {
				return
			}
			mu.Lock()
			result[guest.VMID] = ifaces
			mu.Unlock()
		}(g)
	}
	wg.Wait()
	return result
}

// maxConcurrentNodeNetworkFetches bounds how many Proxmox nodes are queried
// for live guest network interfaces at once from AllGuestNetworks, so a
// deployment with many nodes doesn't burst an unbounded number of goroutines
// (each node itself already fans out one goroutine per running guest).
const maxConcurrentNodeNetworkFetches = 4

// AllGuestNetworks fetches live guest network interfaces for every running
// VM/LXC guest across all Proxmox connections/nodes. It backs the Network
// page's IP inventory: a real-time, non-persisted snapshot (no caching, no
// DB storage of the resulting IPs) — same live-call approach the Proxmox
// node view already uses per node, just fanned out across all nodes.
func (s *Service) AllGuestNetworks(ctx context.Context) (map[string]map[int][]proxmoxclient.GuestNetworkIface, error) {
	nodes, err := s.repo.ListProxmoxNodes(ctx)
	if err != nil {
		return nil, err
	}
	result := make(map[string]map[int][]proxmoxclient.GuestNetworkIface, len(nodes))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, maxConcurrentNodeNetworkFetches)
	for _, n := range nodes {
		wg.Add(1)
		sem <- struct{}{}
		go func(node models.ProxmoxNode) {
			defer wg.Done()
			defer func() { <-sem }()
			defer safego.Recover(ctx, "proxmox.AllGuestNetworks")

			secret, conn, serr := s.resolveSecret(ctx, node.ConnectionID)
			if serr != nil {
				return
			}
			client := proxmoxclient.New(conn.APIURL, conn.TokenID, secret, conn.InsecureSkipVerify)
			guests, gerr := s.repo.ListProxmoxGuestsByNode(ctx, node.ConnectionID, node.NodeName)
			if gerr != nil {
				return
			}
			nets := fetchGuestNetworksForNode(ctx, client, &node, guests)
			if len(nets) == 0 {
				return
			}
			mu.Lock()
			result[node.ID] = nets
			mu.Unlock()
		}(n)
	}
	wg.Wait()
	return result, nil
}

// validGuestAction whitelists the power actions this server will forward to
// PVE — deliberately excludes the hard "stop" (immediate power-off, no
// graceful shutdown) to keep this feature's blast radius limited to actions
// an admin can't easily make worse by clicking twice.
var validGuestAction = map[string]bool{"start": true, "shutdown": true, "reboot": true}

// GuestAction issues a start/shutdown/reboot power action on a VM or LXC
// container, resolving its connection/node from the stored guest record.
func (s *Service) GuestAction(ctx context.Context, guestID, action string, actor Actor) (string, error) {
	if !validGuestAction[action] {
		return "", apperr.Validation("invalid guest action")
	}
	guest, err := s.repo.GetProxmoxGuestByID(ctx, guestID)
	if err != nil {
		return "", apperr.NotFound("guest not found")
	}
	secret, conn, err := s.resolveSecret(ctx, guest.ConnectionID)
	if err != nil {
		return "", err
	}
	client := proxmoxclient.New(conn.APIURL, conn.TokenID, secret, conn.InsecureSkipVerify)
	details := fmt.Sprintf("action=%s node=%s vmid=%d type=%s", action, guest.NodeName, guest.VMID, guest.GuestType)
	upid, err := client.GuestAction(guest.NodeName, guest.VMID, guest.GuestType, action)
	if err != nil {
		err = apperr.BadGateway(err.Error())
		s.audit(ctx, actor, "proxmox_guest_action", details, err)
		return "", err
	}
	s.audit(ctx, actor, "proxmox_guest_action", details+" upid="+upid, nil)
	return upid, nil
}

// consoleTarget resolves a guest to the PVE client and console-only user
// credentials both console kinds need, after checking the guest is of the
// expected type. The guest is returned even on error, once resolved, so the
// WS handler can still attribute an audit entry to it.
//
// The console needs the connection's console-only PVE user credentials in
// addition to its API token: PVE's vncwebsocket upgrade endpoint doesn't
// accept token auth (see proxmoxclient.Client.login).
func (s *Service) consoleTarget(ctx context.Context, guestID, guestType string, wrongType *apperr.Error) (*models.ProxmoxGuest, *proxmoxclient.Client, string, string, error) {
	guest, err := s.repo.GetProxmoxGuestByID(ctx, guestID)
	if err != nil || guest == nil {
		return nil, nil, "", "", apperr.NotFound("guest not found").I18n(apperr.CodeProxmoxGuestNotFound, nil)
	}
	if guest.GuestType != guestType {
		return guest, nil, "", "", wrongType
	}
	secret, conn, err := s.resolveSecret(ctx, guest.ConnectionID)
	if err != nil {
		return guest, nil, "", "", err
	}
	pveUsername, pvePassword, err := s.repo.GetProxmoxConsoleCredentials(ctx, guest.ConnectionID)
	if err != nil {
		return guest, nil, "", "", err
	}
	if pveUsername == "" || pvePassword == "" {
		return guest, nil, "", "", apperr.Validation("PVE console is not configured for this connection: credentials required").I18n(apperr.CodeProxmoxConsoleNotConfigured, nil)
	}
	return guest, proxmoxclient.New(conn.APIURL, conn.TokenID, secret, conn.InsecureSkipVerify), pveUsername, pvePassword, nil
}

// OpenGuestConsole resolves an LXC guest to its Proxmox connection/node and
// opens a live termproxy console session on it. QEMU VMs use the VNC
// console instead (OpenGuestVNC): termproxy only exists for containers.
// The resolved guest is also returned so the caller (the WS handler) can log
// an audit entry with node/vmid without a second lookup.
func (s *Service) OpenGuestConsole(ctx context.Context, guestID string) (*models.ProxmoxGuest, *proxmoxclient.TermSession, error) {
	wrongType := apperr.Validation("the terminal console is for LXC containers: use the VNC console for QEMU VMs").I18n(apperr.CodeProxmoxConsoleQemuUnsupported, nil)
	guest, client, pveUsername, pvePassword, err := s.consoleTarget(ctx, guestID, "lxc", wrongType)
	if err != nil {
		return guest, nil, err
	}
	session, err := client.OpenLXCConsole(ctx, guest.NodeName, guest.VMID, pveUsername, pvePassword)
	if err != nil {
		return guest, nil, apperr.BadGateway(err.Error())
	}
	return guest, session, nil
}

// OpenGuestVNC resolves a QEMU VM to its Proxmox connection/node and opens an
// authenticated VNC (RFB) session on its display — same credentials and
// guest resolution as OpenGuestConsole, different PVE endpoints (vncproxy
// instead of termproxy) and wire protocol (see proxmoxclient.OpenQEMUVNC).
func (s *Service) OpenGuestVNC(ctx context.Context, guestID string) (*models.ProxmoxGuest, *proxmoxclient.VNCSession, error) {
	wrongType := apperr.Validation("the VNC console is only available for QEMU VMs").I18n(apperr.CodeProxmoxVNCQemuOnly, nil)
	guest, client, pveUsername, pvePassword, err := s.consoleTarget(ctx, guestID, "vm", wrongType)
	if err != nil {
		return guest, nil, err
	}
	session, err := client.OpenQEMUVNC(ctx, guest.NodeName, guest.VMID, pveUsername, pvePassword)
	if err != nil {
		return guest, nil, apperr.BadGateway(err.Error())
	}
	return guest, session, nil
}

// MigrateGuest migrates a guest to target; guestType defaults to "vm".
func (s *Service) MigrateGuest(ctx context.Context, nodeID string, vmid int, guestType, target string, online bool, actor Actor) (string, error) {
	if guestType == "" {
		guestType = "vm"
	}
	node, client, err := s.nodeClient(ctx, nodeID)
	if err != nil {
		return "", err
	}
	details := fmt.Sprintf("node=%s vmid=%d type=%s target=%s online=%t", node.NodeName, vmid, guestType, target, online)
	upid, err := client.MigrateGuest(node.NodeName, vmid, guestType, target, online)
	if err != nil {
		err = apperr.BadGateway(err.Error())
		s.audit(ctx, actor, "proxmox_guest_migrate", details, err)
		return "", err
	}
	s.audit(ctx, actor, "proxmox_guest_migrate", details+" upid="+upid, nil)
	return upid, nil
}

var validServiceAction = map[string]bool{"start": true, "stop": true, "restart": true, "reload": true}

func (s *Service) NodeServiceAction(ctx context.Context, nodeID, service, action string, actor Actor) (string, error) {
	if !validServiceAction[action] {
		return "", apperr.Validation(fmt.Sprintf("invalid action %q; allowed: start stop restart reload", action))
	}
	node, client, err := s.nodeClient(ctx, nodeID)
	if err != nil {
		return "", err
	}
	details := fmt.Sprintf("node=%s service=%s action=%s", node.NodeName, service, action)
	upid, err := client.NodeServiceAction(node.NodeName, service, action)
	if err != nil {
		err = apperr.BadGateway(err.Error())
		s.audit(ctx, actor, "proxmox_node_service_action", details, err)
		return "", err
	}
	s.audit(ctx, actor, "proxmox_node_service_action", details+" upid="+upid, nil)
	return upid, nil
}

func nonNilMetrics(v []models.SystemMetrics) []models.SystemMetrics {
	if v == nil {
		return []models.SystemMetrics{}
	}
	return v
}
