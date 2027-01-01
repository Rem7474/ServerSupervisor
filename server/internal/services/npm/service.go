// Package npm is the application/service layer for the Nginx Proxy Manager
// integration. It owns the business logic for testing connections, previewing
// proxy hosts, and importing selected hosts as uptime probes + SSL certificates.
package npm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/npmclient"
	"github.com/serversupervisor/server/internal/synthetic"
)

// Repository is the data-access port the service depends on. *database.DB
// satisfies it structurally; tests provide an in-memory fake.
type Repository interface {
	CreateNPMConnection(ctx context.Context, req models.NPMConnectionRequest) (*models.NPMConnection, error)
	ListNPMConnections(ctx context.Context) ([]models.NPMConnection, error)
	GetNPMConnectionByID(ctx context.Context, id string) (*models.NPMConnection, error)
	GetEnabledNPMConnections(ctx context.Context) ([]database.NPMConnectionFull, error)
	GetNPMConnectionSecret(ctx context.Context, id string) (string, error)
	UpdateNPMConnection(ctx context.Context, id string, req models.NPMConnectionRequest) (*models.NPMConnection, error)
	DeleteNPMConnection(ctx context.Context, id string) error
	UpdateNPMConnectionSuccess(ctx context.Context, id string) error
	UpdateNPMConnectionError(ctx context.Context, id string, errMsg string) error

	UpsertNPMProxyHost(ctx context.Context, h models.NPMProxyHost) (*models.NPMProxyHost, error)
	ListNPMProxyHosts(ctx context.Context, connectionID string) ([]models.NPMProxyHost, error)
	ListAllNPMProxyHostsEnriched(ctx context.Context) ([]models.NPMProxyHostEnriched, error)
	GetNPMProxyHostByID(ctx context.Context, id string) (*models.NPMProxyHost, error)
	UpdateNPMProxyHostSettings(ctx context.Context, id string, monitoring, uptime, ssl bool) error
	UpdateNPMProxyHostNPMEnabled(ctx context.Context, id string, enabled bool) error
	GetNPMProxyHostsByConnectionNPMIDs(ctx context.Context, connectionID string) (map[int]models.NPMProxyHost, error)
	RefreshNPMProxyHostSeen(ctx context.Context, connectionID string, npmID int, npmEnabled bool, lastSeenAt time.Time) error

	ListNPMHostProbes(ctx context.Context, hostID string) ([]models.UptimeProbe, error)
	FindFreeUptimeProbe(ctx context.Context, target string) (string, error)
	LinkUptimeProbe(ctx context.Context, probeID, hostID, domain string) error
	ReleaseUptimeProbe(ctx context.Context, probeID string) error
	SetNPMHostProbesEnabled(ctx context.Context, hostID string, enabled bool) error
	CreateUptimeProbe(ctx context.Context, p models.UptimeProbe) (*models.UptimeProbe, error)
	UpdateUptimeProbe(ctx context.Context, p models.UptimeProbe) error

	ListNPMHostCertificates(ctx context.Context, hostID string) ([]models.SSLCertificate, error)
	FindFreeSSLCertificate(ctx context.Context, host string) (string, error)
	LinkSSLCertificate(ctx context.Context, certID, hostID, domain string) error
	ReleaseSSLCertificate(ctx context.Context, certID string) error
	SetNPMHostCertificatesEnabled(ctx context.Context, hostID string, enabled bool) error
	CreateSSLCertificate(ctx context.Context, c models.SSLCertificate) (*models.SSLCertificate, error)
	UpdateSSLCertificate(ctx context.Context, c models.SSLCertificate) error
	UpdateSSLCertificateCheckResult(ctx context.Context, c models.SSLCertificate) error
	InsertSSLCertificateEventIfNew(ctx context.Context, ev models.SSLCertificateEvent) error
}

// AuthFn authenticates against an NPM instance and returns a Bearer token.
// Injected so tests can avoid real network I/O.
type AuthFn func(ctx context.Context, apiURL, identity, secret string) (string, error)

// ListFn fetches proxy hosts from an NPM instance using a Bearer token.
type ListFn func(ctx context.Context, apiURL, token string) ([]npmclient.ProxyHost, error)

// AccessListsFn fetches the access lists of an NPM instance.
type AccessListsFn func(ctx context.Context, apiURL, token string) ([]npmclient.AccessList, error)

// CertCheckFn runs a TLS handshake check for an SSL certificate.
type CertCheckFn func(ctx context.Context, c models.SSLCertificate) models.SSLCertificate

// Service holds the NPM use-cases.
type Service struct {
	repo        Repository
	authFn      AuthFn
	listFn      ListFn
	aclFn       AccessListsFn
	checkCertFn CertCheckFn
}

// NewService wires the service with the production NPM client.
func NewService(repo Repository) *Service {
	return &Service{
		repo:        repo,
		authFn:      npmclient.Authenticate,
		listFn:      npmclient.GetProxyHosts,
		aclFn:       npmclient.GetAccessLists,
		checkCertFn: synthetic.CheckCertificate,
	}
}

// ─── Connection CRUD ─────────────────────────────────────────────────────────

func (s *Service) CreateConnection(ctx context.Context, req models.NPMConnectionRequest) (*models.NPMConnection, error) {
	if req.Secret == "" {
		return nil, apperr.Validation("secret is required when creating a connection")
	}
	return s.repo.CreateNPMConnection(ctx, req)
}

func (s *Service) ListConnections(ctx context.Context) ([]models.NPMConnection, error) {
	conns, err := s.repo.ListNPMConnections(ctx)
	if err != nil {
		return nil, err
	}
	if conns == nil {
		conns = []models.NPMConnection{}
	}
	return conns, nil
}

func (s *Service) GetConnection(ctx context.Context, id string) (*models.NPMConnection, error) {
	c, err := s.repo.GetNPMConnectionByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.NotFound("npm connection not found")
	}
	return c, err
}

func (s *Service) UpdateConnection(ctx context.Context, id string, req models.NPMConnectionRequest) (*models.NPMConnection, error) {
	if _, err := s.GetConnection(ctx, id); err != nil {
		return nil, err
	}
	return s.repo.UpdateNPMConnection(ctx, id, req)
}

func (s *Service) DeleteConnection(ctx context.Context, id string) error {
	if _, err := s.GetConnection(ctx, id); err != nil {
		return err
	}
	// npm_proxy_hosts cascades on delete, but the SSL certs / uptime probes it
	// links to only get their FK SET NULL — left as-is they'd stay enabled
	// forever as orphans the SSL/uptime background workers keep checking with
	// no UI path back to them. Disable them first.
	if hosts, err := s.repo.ListNPMProxyHosts(ctx, id); err == nil {
		s.disableLinkedMonitoring(ctx, hosts)
	}
	return s.repo.DeleteNPMConnection(ctx, id)
}

// disableLinkedMonitoring disables the uptime probes / SSL certificates linked
// to each given proxy host, without touching the proxy host row itself.
func (s *Service) disableLinkedMonitoring(ctx context.Context, hosts []models.NPMProxyHost) {
	for _, h := range hosts {
		_ = s.repo.SetNPMHostProbesEnabled(ctx, h.ID, false)
		_ = s.repo.SetNPMHostCertificatesEnabled(ctx, h.ID, false)
	}
}

// ─── Test ────────────────────────────────────────────────────────────────────

// TestConnection authenticates against NPM and lists proxy hosts without
// modifying any DB state. Returns nil on success.
func (s *Service) TestConnection(ctx context.Context, apiURL, identity, secret string) error {
	token, err := s.authFn(ctx, apiURL, identity, secret)
	if err != nil {
		return err
	}
	_, err = s.listFn(ctx, apiURL, token)
	return err
}

// ─── Global proxy host list ──────────────────────────────────────────────────

// ListAllProxyHosts returns every imported proxy host across all connections,
// enriched with connection name and live uptime/SSL status.
func (s *Service) ListAllProxyHosts(ctx context.Context) ([]models.NPMProxyHostEnriched, error) {
	hosts, err := s.repo.ListAllNPMProxyHostsEnriched(ctx)
	if err != nil {
		return nil, err
	}
	if hosts == nil {
		hosts = []models.NPMProxyHostEnriched{}
	}
	return hosts, nil
}

// ─── Monitoring toggles ───────────────────────────────────────────────────────

// UpdateProxyHostMonitoring applies monitoring toggle changes to every domain of
// the host, and creates the uptime probes / SSL certificates still missing.
func (s *Service) UpdateProxyHostMonitoring(ctx context.Context, id string, req models.NPMProxyHostUpdateRequest) (*models.NPMProxyHostEnriched, error) {
	host, err := s.repo.GetNPMProxyHostByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.NotFound("npm proxy host not found")
	}
	if err != nil {
		return nil, err
	}

	var monitoring bool
	uptime := host.UptimeMonitoringEnabled
	ssl := host.SSLMonitoringEnabled

	switch {
	case req.MonitoringEnabled != nil && !*req.MonitoringEnabled:
		// Master OFF → disable everything.
		monitoring, uptime, ssl = false, false, false
	case req.MonitoringEnabled != nil && *req.MonitoringEnabled:
		// Master ON → enable both sub-flags (user can refine afterwards).
		monitoring, uptime, ssl = true, true, true
	default:
		// Individual sub-flag change.
		if req.UptimeMonitoringEnabled != nil {
			uptime = *req.UptimeMonitoringEnabled
		}
		if req.SSLMonitoringEnabled != nil {
			ssl = *req.SSLMonitoringEnabled
		}
		monitoring = uptime || ssl
	}

	if err := s.repo.UpdateNPMProxyHostSettings(ctx, id, monitoring, uptime, ssl); err != nil {
		return nil, err
	}
	host.MonitoringEnabled, host.UptimeMonitoringEnabled, host.SSLMonitoringEnabled = monitoring, uptime, ssl
	if err := s.syncLinkedMonitoring(ctx, host); err != nil {
		return nil, err
	}
	if err := s.repo.SetNPMHostProbesEnabled(ctx, id, monitoring && uptime); err != nil {
		return nil, err
	}
	if err := s.repo.SetNPMHostCertificatesEnabled(ctx, id, monitoring && ssl); err != nil {
		return nil, err
	}
	if err := s.checkNewCertificates(ctx, host); err != nil {
		return nil, err
	}

	all, err := s.repo.ListAllNPMProxyHostsEnriched(ctx)
	if err != nil {
		return nil, err
	}
	for _, e := range all {
		if e.ID == id {
			return &e, nil
		}
	}
	return &models.NPMProxyHostEnriched{NPMProxyHost: *host}, nil
}

// SetNPMProxyHostEnabled enables or disables a proxy host in NPM via its API,
// then updates the local DB state. Disabling cascades monitoring off.
func (s *Service) SetNPMProxyHostEnabled(ctx context.Context, proxyHostID string, enable bool) (*models.NPMProxyHostEnriched, error) {
	host, err := s.repo.GetNPMProxyHostByID(ctx, proxyHostID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.NotFound("npm proxy host not found")
	}
	if err != nil {
		return nil, err
	}

	conn, err := s.GetConnection(ctx, host.ConnectionID)
	if err != nil {
		return nil, err
	}
	secret, err := s.repo.GetNPMConnectionSecret(ctx, host.ConnectionID)
	if err != nil {
		return nil, fmt.Errorf("retrieve npm secret: %w", err)
	}
	token, err := s.authFn(ctx, conn.APIURL, conn.Identity, secret)
	if err != nil {
		return nil, fmt.Errorf("NPM authenticate: %w", err)
	}

	if enable {
		if err := npmclient.EnableProxyHost(ctx, conn.APIURL, token, host.NPMID); err != nil {
			return nil, err
		}
	} else {
		if err := npmclient.DisableProxyHost(ctx, conn.APIURL, token, host.NPMID); err != nil {
			return nil, err
		}
	}

	_ = s.repo.UpdateNPMProxyHostNPMEnabled(ctx, proxyHostID, enable)

	// Disabling in NPM cascades monitoring off.
	if !enable && host.MonitoringEnabled {
		falseVal := false
		_, _ = s.UpdateProxyHostMonitoring(ctx, proxyHostID, models.NPMProxyHostUpdateRequest{
			MonitoringEnabled: &falseVal,
		})
	}

	all, err := s.repo.ListAllNPMProxyHostsEnriched(ctx)
	if err != nil {
		return nil, err
	}
	for _, e := range all {
		if e.ID == proxyHostID {
			return &e, nil
		}
	}
	return &models.NPMProxyHostEnriched{NPMProxyHost: *host}, nil
}

// ─── Background refresh ───────────────────────────────────────────────────────

// RefreshSync fetches all proxy hosts from NPM and upserts them into the DB.
// New hosts are added with monitoring disabled; existing hosts keep their monitoring state.
// When NPM reports a host as disabled, monitoring is cascaded off automatically.
func (s *Service) RefreshSync(ctx context.Context, connectionID string) error {
	conn, err := s.GetConnection(ctx, connectionID)
	if err != nil {
		return err
	}
	secret, err := s.repo.GetNPMConnectionSecret(ctx, connectionID)
	if err != nil {
		return err
	}

	token, err := s.authFn(ctx, conn.APIURL, conn.Identity, secret)
	if err != nil {
		_ = s.repo.UpdateNPMConnectionError(ctx, connectionID, err.Error())
		return err
	}
	hosts, err := s.listFn(ctx, conn.APIURL, token)
	if err != nil {
		_ = s.repo.UpdateNPMConnectionError(ctx, connectionID, err.Error())
		return err
	}

	localOnly, err := s.localOnlyHosts(ctx, connectionID, conn.APIURL, token, hosts)
	if err != nil {
		return err
	}

	falseVal := false
	seenNPMIDs := make(map[int]bool, len(hosts))
	for _, h := range hosts {
		seenNPMIDs[h.ID] = true
		stored, err := s.repo.UpsertNPMProxyHost(ctx, models.NPMProxyHost{
			ConnectionID: connectionID,
			NPMID:        h.ID,
			DomainNames:  h.DomainNames,
			ForwardHost:  h.ForwardHost,
			ForwardPort:  h.ForwardPort,
			SSLEnabled:   h.SSLEnabled(),
			NPMEnabled:   h.Enabled,
			ForwardAuth:  h.ForwardAuth(),
			LocalOnly:    localOnly[h.ID],
		})
		if err != nil {
			continue
		}
		// Auto-disable monitoring when NPM reports the host as disabled.
		if !h.Enabled && stored.MonitoringEnabled {
			_, _ = s.UpdateProxyHostMonitoring(ctx, stored.ID, models.NPMProxyHostUpdateRequest{
				MonitoringEnabled: &falseVal,
			})
		} else if !stored.SSLEnabled && stored.SSLMonitoringEnabled {
			// Auto-disable SSL monitoring when SSL is removed in NPM.
			_, _ = s.UpdateProxyHostMonitoring(ctx, stored.ID, models.NPMProxyHostUpdateRequest{
				SSLMonitoringEnabled: &falseVal,
			})
		}
		// Read again: the cascades above may have switched a flag.
		if stored, err = s.repo.GetNPMProxyHostByID(ctx, stored.ID); err != nil {
			continue
		}
		if err := s.syncLinkedMonitoring(ctx, stored); err != nil {
			slog.WarnContext(ctx, "NPM monitoring of a proxy host not aligned with its domains",
				"proxy_host_id", stored.ID, "error", err)
			continue
		}
		if err := s.checkNewCertificates(ctx, stored); err != nil {
			slog.WarnContext(ctx, "NPM certificates of a proxy host not checked", "proxy_host_id", stored.ID, "error", err)
		}
	}

	// A host that has been deleted from NPM outright (not just toggled off)
	// never appears in `hosts` at all, so the loop above never sees it. Left
	// alone, its linked cert/probe stay enabled and become invisible orphans
	// (see DeleteConnection above for the same underlying gap), and its domain
	// still reads as served. Mark it disabled and cascade monitoring off. Only a
	// successful read gets here: an unreachable NPM disables nothing.
	if existing, err := s.repo.ListNPMProxyHosts(ctx, connectionID); err == nil {
		for _, h := range existing {
			if seenNPMIDs[h.NPMID] {
				continue
			}
			if h.NPMEnabled {
				_ = s.repo.UpdateNPMProxyHostNPMEnabled(ctx, h.ID, false)
			}
			if h.MonitoringEnabled {
				_, _ = s.UpdateProxyHostMonitoring(ctx, h.ID, models.NPMProxyHostUpdateRequest{
					MonitoringEnabled: &falseVal,
				})
			}
		}
	}

	return s.repo.UpdateNPMConnectionSuccess(ctx, connectionID)
}

// syncLinkedMonitoring gives every domain of a proxy host its own uptime probe
// and SSL certificate while their monitoring is on, and keeps those that exist
// aligned with the domains and the scheme NPM reports.
func (s *Service) syncLinkedMonitoring(ctx context.Context, host *models.NPMProxyHost) error {
	domains := monitoredDomains(host.DomainNames)
	if len(domains) == 0 {
		return nil
	}
	if err := s.syncProbes(ctx, host, domains); err != nil {
		return err
	}
	return s.syncCertificates(ctx, host, domains)
}

func (s *Service) syncProbes(ctx context.Context, host *models.NPMProxyHost, domains []string) error {
	probes, err := s.repo.ListNPMHostProbes(ctx, host.ID)
	if err != nil {
		return err
	}
	held := make([]string, len(probes))
	for i, p := range probes {
		held[i] = p.NPMDomain
	}
	assigned, missing := assignDomains(held, domains)

	for i, p := range probes {
		domain := assigned[i]
		if domain == "" {
			if err := s.repo.ReleaseUptimeProbe(ctx, p.ID); err != nil {
				return err
			}
			continue
		}
		if domain != p.NPMDomain {
			if err := s.repo.LinkUptimeProbe(ctx, p.ID, host.ID, domain); err != nil {
				return err
			}
		}
		name := p.Name
		if name == p.NPMDomain { // not one the user chose
			name = domain
		}
		if target := domainTarget(host, domain); p.Name != name || p.Target != target {
			p.Name, p.Target = name, target
			if err := s.repo.UpdateUptimeProbe(ctx, p); err != nil {
				return err
			}
		}
	}

	if !host.MonitoringEnabled || !host.UptimeMonitoringEnabled {
		return nil
	}
	for _, domain := range missing {
		if err := s.addProbe(ctx, host, domain); err != nil {
			return err
		}
	}
	return nil
}

// addProbe takes over the probe already added by hand for the address of the
// domain, or creates one.
func (s *Service) addProbe(ctx context.Context, host *models.NPMProxyHost, domain string) error {
	target := domainTarget(host, domain)
	free, err := s.repo.FindFreeUptimeProbe(ctx, target)
	if err != nil {
		return err
	}
	if free != "" {
		return s.repo.LinkUptimeProbe(ctx, free, host.ID, domain)
	}
	_, err = s.repo.CreateUptimeProbe(ctx, models.UptimeProbe{
		Name:            domain,
		Type:            "http",
		Target:          target,
		IntervalSec:     60,
		TimeoutSec:      10,
		ExpectedStatus:  200,
		FollowRedirects: true,
		VerifyTLS:       true,
		Enabled:         true,
		NPMProxyHostID:  &host.ID,
		NPMDomain:       domain,
	})
	return err
}

func (s *Service) syncCertificates(ctx context.Context, host *models.NPMProxyHost, domains []string) error {
	certs, err := s.repo.ListNPMHostCertificates(ctx, host.ID)
	if err != nil {
		return err
	}
	held := make([]string, len(certs))
	for i, c := range certs {
		held[i] = c.NPMDomain
	}
	assigned, missing := assignDomains(held, domains)

	for i, c := range certs {
		domain := assigned[i]
		if domain == "" {
			if err := s.repo.ReleaseSSLCertificate(ctx, c.ID); err != nil {
				return err
			}
			continue
		}
		if domain != c.NPMDomain {
			if err := s.repo.LinkSSLCertificate(ctx, c.ID, host.ID, domain); err != nil {
				return err
			}
		}
		if err := s.alignCertificate(ctx, c, domain); err != nil {
			return err
		}
	}

	if !host.MonitoringEnabled || !host.SSLMonitoringEnabled || !host.SSLEnabled {
		return nil
	}
	for _, domain := range missing {
		if err := s.addCertificate(ctx, host, domain); err != nil {
			return err
		}
	}
	return nil
}

// alignCertificate points a certificate at its domain. What was read for the
// previous one is cleared, so that it never shows under the new name.
func (s *Service) alignCertificate(ctx context.Context, cert models.SSLCertificate, domain string) error {
	address := bareDomain(domain)
	if cert.Host == address {
		return nil
	}
	if cert.Name == cert.NPMDomain { // not one the user chose
		cert.Name = domain
	}
	if cert.ServerName == cert.Host {
		cert.ServerName = address
	}
	cert.Host = address
	if err := s.repo.UpdateSSLCertificate(ctx, cert); err != nil {
		return err
	}
	return s.repo.UpdateSSLCertificateCheckResult(ctx, models.SSLCertificate{ID: cert.ID, DNSNames: []string{}})
}

// addCertificate is addProbe for the certificate of a domain.
func (s *Service) addCertificate(ctx context.Context, host *models.NPMProxyHost, domain string) error {
	address := bareDomain(domain)
	free, err := s.repo.FindFreeSSLCertificate(ctx, address)
	if err != nil {
		return err
	}
	if free != "" {
		return s.repo.LinkSSLCertificate(ctx, free, host.ID, domain)
	}
	_, err = s.repo.CreateSSLCertificate(ctx, models.SSLCertificate{
		Name:           domain,
		Host:           address,
		Port:           443,
		Enabled:        true,
		NPMProxyHostID: &host.ID,
		NPMDomain:      domain,
	})
	return err
}

// checkNewCertificates reads the certificates never read yet, all at once,
// rather than leave them unknown until the next round of the worker.
func (s *Service) checkNewCertificates(ctx context.Context, host *models.NPMProxyHost) error {
	if !host.SSLEnabled {
		return nil
	}
	certs, err := s.repo.ListNPMHostCertificates(ctx, host.ID)
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	for _, cert := range certs {
		if cert.Enabled && cert.LastCheckedAt == nil {
			wg.Go(func() { s.checkAndPersistCert(ctx, cert) })
		}
	}
	wg.Wait()
	return nil
}

func (s *Service) checkAndPersistCert(ctx context.Context, cert models.SSLCertificate) {
	if s.checkCertFn == nil {
		return
	}
	checked := s.checkCertFn(ctx, cert)
	_ = s.repo.UpdateSSLCertificateCheckResult(ctx, checked)
	if checked.SerialNumber != "" {
		_ = s.repo.InsertSSLCertificateEventIfNew(ctx, models.SSLCertificateEvent{
			CertificateID: checked.ID,
			SerialNumber:  checked.SerialNumber,
			ValidFrom:     checked.ValidFrom,
			ValidTo:       checked.ValidTo,
			Issuer:        checked.Issuer,
			Subject:       checked.Subject,
		})
	}
}

// localOnlyHosts says, by NPM id, which hosts their access list keeps to the
// local network. A list that cannot be read (rights of the NPM account, older
// version) does not stop the sync: its hosts keep what was last recorded.
func (s *Service) localOnlyHosts(ctx context.Context, connectionID, apiURL, token string, hosts []npmclient.ProxyHost) (map[int]bool, error) {
	out := map[int]bool{}
	if !slices.ContainsFunc(hosts, func(h npmclient.ProxyHost) bool { return h.AccessListID > 0 }) {
		return out, nil
	}
	lists, readErr := s.aclFn(ctx, apiURL, token)
	byID := make(map[int]npmclient.AccessList, len(lists))
	for _, l := range lists {
		byID[l.ID] = l
	}
	stored, err := s.repo.GetNPMProxyHostsByConnectionNPMIDs(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	unread := 0
	for _, h := range hosts {
		if h.AccessListID == 0 {
			continue
		}
		if list, ok := byID[h.AccessListID]; ok {
			out[h.ID] = list.LocalOnly(h.ForwardAuth())
		} else {
			out[h.ID] = stored[h.ID].LocalOnly
			unread++
		}
	}
	if unread > 0 {
		slog.WarnContext(ctx, "NPM access lists not read, keeping what was last recorded",
			"connection_id", connectionID, "hosts", unread, "error", readErr)
	}
	return out, nil
}

// RefreshAllEnabled calls RefreshSync for every enabled connection whose
// last_success_at is older than poll_interval_sec (or has never run).
// Called periodically by the background poller.
func (s *Service) RefreshAllEnabled(ctx context.Context) {
	conns, err := s.repo.GetEnabledNPMConnections(ctx)
	if err != nil {
		return
	}
	for _, conn := range conns {
		if conn.LastSuccessAt != nil && time.Since(*conn.LastSuccessAt) < time.Duration(conn.PollIntervalSec)*time.Second {
			continue
		}
		_ = s.RefreshSync(ctx, conn.ID)
	}
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

// bareDomain returns a domain without scheme nor trailing slash.
func bareDomain(domain string) string {
	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimPrefix(domain, "http://")
	return strings.TrimRight(domain, "/")
}

func domainTarget(host *models.NPMProxyHost, domain string) string {
	scheme := "http" // what the proxy serves without a certificate
	if host.SSLEnabled {
		scheme = "https"
	}
	return scheme + "://" + bareDomain(domain)
}

// monitoredDomains returns the domains that can be watched: a wildcard is no
// address to open. A host that only has wildcards keeps its first name.
func monitoredDomains(domains []string) []string {
	out := make([]string, 0, len(domains))
	for _, d := range domains {
		if bareDomain(d) != "" && !strings.Contains(d, "*") && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	if len(out) == 0 && len(domains) > 0 && bareDomain(domains[0]) != "" {
		return domains[:1]
	}
	return out
}

// assignDomains gives each record its domain: the one it holds when the host
// still has it, else one that has no record yet, the host having been renamed.
// A record left without a domain gets "". missing lists the domains left without
// a record.
func assignDomains(held, domains []string) (assigned, missing []string) {
	for _, d := range domains {
		if !slices.Contains(held, d) {
			missing = append(missing, d)
		}
	}
	assigned = make([]string, len(held))
	for i, d := range held {
		if slices.Contains(domains, d) {
			assigned[i] = d
		} else if len(missing) > 0 {
			assigned[i], missing = missing[0], missing[1:]
		}
	}
	return assigned, missing
}

// ListProxyHosts returns all already-imported proxy hosts for a connection.
func (s *Service) ListProxyHosts(ctx context.Context, connectionID string) ([]models.NPMProxyHost, error) {
	hosts, err := s.repo.ListNPMProxyHosts(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	if hosts == nil {
		hosts = []models.NPMProxyHost{}
	}
	return hosts, nil
}
