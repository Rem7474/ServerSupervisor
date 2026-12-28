package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"github.com/serversupervisor/server/internal/alerts"
	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/cookies"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/dispatch"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/gitprovider"
	"github.com/serversupervisor/server/internal/handlers"
	"github.com/serversupervisor/server/internal/logstore"
	"github.com/serversupervisor/server/internal/mcpserver"
	"github.com/serversupervisor/server/internal/metrics"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/networkview"
	"github.com/serversupervisor/server/internal/safego"
	"github.com/serversupervisor/server/internal/scheduler"
	alertrulesvc "github.com/serversupervisor/server/internal/services/alertrule"
	apikeysvc "github.com/serversupervisor/server/internal/services/apikey"
	aptsvc "github.com/serversupervisor/server/internal/services/apt"
	auditsvc "github.com/serversupervisor/server/internal/services/audit"
	authnsvc "github.com/serversupervisor/server/internal/services/authn"
	backupsvc "github.com/serversupervisor/server/internal/services/backup"
	configsvc "github.com/serversupervisor/server/internal/services/config"
	dashboardsvc "github.com/serversupervisor/server/internal/services/dashboard"
	discoverysvc "github.com/serversupervisor/server/internal/services/discovery"
	dockersvc "github.com/serversupervisor/server/internal/services/docker"
	exposuresvc "github.com/serversupervisor/server/internal/services/exposure"
	featuressvc "github.com/serversupervisor/server/internal/services/features"
	gitwebhooksvc "github.com/serversupervisor/server/internal/services/gitwebhook"
	hostsvc "github.com/serversupervisor/server/internal/services/host"
	hostgroupsvc "github.com/serversupervisor/server/internal/services/hostgroup"
	hostpermsvc "github.com/serversupervisor/server/internal/services/hostperm"
	inventorysvc "github.com/serversupervisor/server/internal/services/inventory"
	"github.com/serversupervisor/server/internal/services/logdetect"
	logssvc "github.com/serversupervisor/server/internal/services/logs"
	maintenancesvc "github.com/serversupervisor/server/internal/services/maintenance"
	netpolicysvc "github.com/serversupervisor/server/internal/services/netpolicy"
	networksvc "github.com/serversupervisor/server/internal/services/network"
	notifssvc "github.com/serversupervisor/server/internal/services/notifications"
	npmsvc "github.com/serversupervisor/server/internal/services/npm"
	oauthsvc "github.com/serversupervisor/server/internal/services/oauth"
	oidcsvc "github.com/serversupervisor/server/internal/services/oidc"
	proxmoxsvc "github.com/serversupervisor/server/internal/services/proxmox"
	pullsvc "github.com/serversupervisor/server/internal/services/pullrequests"
	pushsvc "github.com/serversupervisor/server/internal/services/push"
	releasetrackersvc "github.com/serversupervisor/server/internal/services/releasetracker"
	runbooksvc "github.com/serversupervisor/server/internal/services/runbook"
	scheduledtasksvc "github.com/serversupervisor/server/internal/services/scheduledtask"
	settingssvc "github.com/serversupervisor/server/internal/services/settings"
	sslsvc "github.com/serversupervisor/server/internal/services/ssl"
	statuspagesvc "github.com/serversupervisor/server/internal/services/statuspage"
	systemsvc "github.com/serversupervisor/server/internal/services/system"
	upssvc "github.com/serversupervisor/server/internal/services/ups"
	uptimesvc "github.com/serversupervisor/server/internal/services/uptime"
	usersvc "github.com/serversupervisor/server/internal/services/user"
	vulnwatchsvc "github.com/serversupervisor/server/internal/services/vulnwatch"
	weblogssvc "github.com/serversupervisor/server/internal/services/weblogs"
	"github.com/serversupervisor/server/internal/ws"
)

// SetupRouter wires all handlers and registers route groups.
// The caller is responsible for starting long-running poller services after this function returns.
// The returned cleanup func must be called on shutdown to stop background goroutines (rate limiters).
func SetupRouter(db *database.DB, cfg *config.Config, notifHub *ws.NotificationHub, bus *events.Bus, sched *scheduler.TaskScheduler, dispatcher *dispatch.Dispatcher) (*gin.Engine, *handlers.ReleaseTrackerHandler, *handlers.ProxmoxHandler, *handlers.NPMHandler, *handlers.UPSHandler, *handlers.PullRequestsHandler, func()) {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	configureTrustedProxies(r, cfg.TrustedProxyCIDRs)
	r.Use(gin.Recovery())
	r.Use(RequestIDMiddleware())
	r.Use(metrics.Middleware())
	r.Use(RequestLogger())
	r.Use(SecurityHeadersMiddleware())
	r.Use(untrustedProxyWarning(cfg.TrustedProxyCIDRs))
	r.Use(BodyLimitMiddleware())
	r.Use(CORSMiddleware(cfg.BaseURL, cfg.AllowedOrigins))
	// The SPA bundle and the JSON API are both served straight from this
	// process (registerStaticFiles below, plus every /api route), so without
	// this they go out uncompressed: a single host-detail page load transfers
	// ~7 MB of JS/CSS/JSON that gzip takes down to roughly a tenth of that.
	// A deployment fronted by a reverse proxy that already compresses gets a
	// no-op here (the proxy strips Accept-Encoding: gzip or compresses the
	// already-compressed body only if misconfigured), so this is safe to
	// enable unconditionally rather than behind a flag.
	//
	// WebSocket upgrades are skipped by the library itself: shouldCompress
	// returns false as soon as the request carries `Connection: Upgrade`, so
	// /api/v1/ws/* and /api/agent/ws keep their raw frames. Images are excluded
	// by the library's own defaults.
	//
	// Do NOT pass gzip.WithMinLength(>0): gin-contrib/gzip v1.2.10 sets
	// `Content-Encoding: gzip` before c.Next() and, when a handler sets
	// `Content-Length` < minLength (which Gin's c.Data and http.ServeContent do
	// on small payloads such as GET /hosts/:id/custom-tasks returning "[]"),
	// gzipWriter.Write writes the raw uncompressed bytes straight to the
	// underlying ResponseWriter without deleting `Content-Encoding: gzip` first
	// — flushing a mismatched header+body that browsers reject with
	// ERR_CONTENT_DECODING_FAILED.
	r.Use(gzip.Gzip(gzip.DefaultCompression))

	ipRateLimiter := NewIPRateLimiter(cfg.RateLimitRPS, cfg.RateLimitBurst)
	r.Use(RateLimiterMiddleware(ipRateLimiter))
	agentRateLimiter := NewIPRateLimiter(cfg.AgentRateLimitRPS, cfg.AgentRateLimitBurst)
	// Per-API-key token buckets, same rate/burst as the per-IP limiter: a key
	// shared by several clients behind different IPs stays bounded too.
	apiKeyRateLimiter := NewIPRateLimiter(cfg.RateLimitRPS, cfg.RateLimitBurst)
	// Stricter limiter for the unauthenticated public webhook receiver (5 req/s, burst 10).
	webhookRateLimiter := NewIPRateLimiter(5, 10)
	// Unauthenticated public status page (JSON + SPA entry point): 2 req/s,
	// burst 10, on top of the service's own 30 s cache.
	statusPageRateLimiter := NewIPRateLimiter(2, 10)

	// Instantiate handlers
	authnService := authnsvc.NewService(db, cfg)
	authH := handlers.NewAuthHandler(authnService, cfg)
	oidcSvc := oidcsvc.NewService(db, authnService, cfg)
	oidcH := handlers.NewOIDCHandler(oidcSvc, cfg)
	hostH := handlers.NewHostHandler(hostsvc.NewService(db, dispatcher, func() string {
		return handlers.ResolveLatestAgentVersion(cfg)
	}, bus))
	proxmoxService := proxmoxsvc.NewService(db, cfg, bus)
	wsH := ws.NewWSHandler(db, cfg, notifHub, bus, func() string {
		return handlers.ResolveLatestAgentVersion(cfg)
	}, proxmoxService)
	dispatcher.SetAgentPusher(wsH.GetAgentHub())
	agentH := handlers.NewAgentHandler(db, cfg, wsH.GetStreamHub(), notifHub, bus)
	aptH := handlers.NewAptHandler(aptsvc.NewService(db, dispatcher), db)
	dockerH := handlers.NewDockerHandler(dockersvc.NewService(db, dispatcher), db)
	systemH := handlers.NewSystemHandler(db, systemsvc.NewService(dispatcher))
	networkSvc := networksvc.NewService(db, func(ctx context.Context) (*models.NetworkSnapshot, error) {
		return networkview.BuildSnapshot(ctx, db)
	}, bus)
	networkH := handlers.NewNetworkHandler(networkSvc)
	auditH := handlers.NewAuditHandler(auditsvc.NewService(db), db)
	userH := handlers.NewUserHandler(usersvc.NewService(db))
	pushSvc := pushsvc.NewService(db)
	alertRulesH := handlers.NewAlertRulesHandler(alertrulesvc.NewService(db, func(rule models.AlertRule) {
		go func() {
			defer safego.Recover(context.Background(), "alerts.ResolveStaleIncidentsForRule")
			alerts.ResolveStaleIncidentsForRule(context.Background(), db, cfg, notifHub, pushSvc, rule)
		}()
	}, alertrulesvc.EngineFuncs{
		MetricValue: func(ctx context.Context, host models.Host, rule models.AlertRule) (float64, bool) {
			return alerts.GetMetricValue(ctx, db, host, rule)
		},
		MatchRule: alerts.MatchRule,
		BuildDockerTargets: func(ctx context.Context, rule models.AlertRule) []models.Host {
			return alerts.BuildDockerTestTargets(ctx, db, rule)
		},
		UPSTargets: func(ctx context.Context, rule models.AlertRule) ([]models.Host, error) {
			return alerts.UPSTargets(ctx, db, rule)
		},
		FetchProxmoxLogs: func(ctx context.Context, rule models.AlertRule) ([]string, time.Time) {
			return alerts.FetchProxmoxAuthFailureLogs(ctx, db, rule)
		},
		LogDetectionRules: logDetectionRulesFor(cfg, db),
	}), db)
	settingsH := handlers.NewSettingsHandler(settingssvc.NewService(db, cfg, func() string {
		return handlers.ResolveLatestAgentVersion(cfg)
	}))
	configH := handlers.NewConfigHandler(configsvc.NewService(db, cfg))
	notifH := handlers.NewNotificationsHandler(notifssvc.NewService(db, func(ctx context.Context, rule models.AlertRule, hostID string) (float64, bool) {
		return alerts.CurrentIncidentValue(ctx, db, rule, hostID)
	}), db)
	pushH := handlers.NewPushHandler(pushSvc)
	scheduledTaskH := handlers.NewScheduledTaskHandler(scheduledtasksvc.NewService(db, sched, dispatcher), db)
	maintenanceH := handlers.NewMaintenanceWindowHandler(maintenancesvc.NewService(db), db)
	gitWebhookH := handlers.NewGitWebhookHandler(gitwebhooksvc.NewService(db, cfg, dispatcher, notifHub, pushSvc))
	releaseTrackerH := handlers.NewReleaseTrackerHandler(releasetrackersvc.NewService(db, cfg, dispatcher, notifHub, pushSvc), db)
	runbookH := handlers.NewRunbooksHandler(runbooksvc.NewService(db, dispatcher))
	backupH := handlers.NewBackupHandler(backupsvc.NewService(db, dispatcher, cfg, notifHub, pushSvc), db)
	exposureH := handlers.NewExposureHandler(exposuresvc.NewService(db, bus), db)
	exposureH.Service().SetFirewallResolver(exposuresvc.NewPVEFirewallResolver(db))
	exposureH.Service().SetDockerMinMajor(func() int { return cfg.ExposureDockerMinMajor })
	agentH.SetExposureIngestor(exposureH.Service())
	inventoryH := handlers.NewInventoryHandler(inventorysvc.NewService(db, bus), db)
	proxmoxService.SetInventorySink(inventoryH.Service())
	inventoryRateLimiter := newInventoryRateLimiter()
	// Authorization and token requests: a client sends a handful an hour.
	oauthRateLimiter := NewIPRateLimiter(2, 20)
	// A client registers once per installation.
	oauthRegisterRateLimiter := NewIPRateLimiter(1, 10)
	// Reading a whole inventory takes a few dozen calls in a row.
	mcpRateLimiter := NewIPRateLimiter(5, 60)
	oauthSvc := oauthsvc.NewService(db, cfg, authnService, oauthsvc.NewChannelNotifier(cfg, pushSvc))
	var logsH *handlers.LogsHandler
	if cfg.LogsEnabled {
		logsH = handlers.NewLogsHandler(logssvc.NewService(logstore.New(cfg.VictoriaLogsURL), cfg.LogsMaxBatchBytes, cfg.LogsHostRate), db)
	}
	agentH.AddCompletionListener(gitWebhookH)
	agentH.AddCompletionListener(releaseTrackerH)
	agentH.AddCompletionListener(runbookH)
	agentH.AddCompletionListener(backupH)

	proxmoxH := handlers.NewProxmoxHandler(proxmoxService)
	hostPermH := handlers.NewHostPermissionHandler(hostpermsvc.NewService(db))
	hostGroupsH := handlers.NewHostGroupsHandler(hostgroupsvc.NewService(db))
	uptimeService, sslService := uptimesvc.NewService(db), sslsvc.NewService(db)
	uptimeH := handlers.NewUptimeHandler(uptimeService)
	vulnWatchService := vulnwatchsvc.NewService(db)
	sslH := handlers.NewSSLHandler(sslService)
	netPolicySvc := netpolicysvc.NewService(db)
	netPolicyH := handlers.NewNetPolicyHandler(netPolicySvc)
	statusPageH := handlers.NewStatusPageHandler(statuspagesvc.NewService(db), spaIndexPath)
	webLogsH := handlers.NewWebLogsHandler(weblogssvc.NewService(db, dispatcher, cfg))
	pullService := pullsvc.NewService(db, gitprovider.NewGitHub(), cfg)
	pullService.LinkWatch(vulnWatchService)
	pullsH := handlers.NewPullRequestsHandler(pullService)
	npmService := npmsvc.NewService(db)
	npmH := handlers.NewNPMHandler(npmService)
	upsService := upssvc.NewService(db, bus)
	upsH := handlers.NewUPSHandler(upsService)
	netPolicySvc.EnableNPM(db, netpolicysvc.DNSResolver(), 0)
	netPolicySvc.EnableCompliance(db)
	npmH.SetAfterPoll(func(ctx context.Context) {
		if err := netPolicySvc.AutoSyncNPM(ctx); err != nil {
			slog.ErrorContext(ctx, "network policy: NPM flow sync failed", "error", err)
		}
	})
	dashboardH := handlers.NewDashboardHandler(dashboardsvc.NewService(db))
	featuresH := handlers.NewFeaturesHandler(featuressvc.NewService(db, cfg.LogsEnabled))
	discoveryAgentSvc := discoverysvc.NewAgentService(db, dispatcher, cfg, wsH.GetStreamHub())
	agentH.AddCommandInterceptor(discoveryAgentSvc)
	agentH.AddCompletionListener(discoveryAgentSvc)
	discoverySweepCtx, stopDiscoverySweep := context.WithCancel(context.Background())
	go discoveryAgentSvc.RunSweeper(discoverySweepCtx)
	discoveryH := handlers.NewDiscoveryHandler(discoverysvc.NewService(db), discoveryAgentSvc)
	apiKeyService := apikeysvc.NewService(db)
	apiKeyH := handlers.NewAPIKeyHandler(apiKeyService)

	networkSvc.SetIPInventoryBuilder(func(ctx context.Context) (*models.NetworkIPInventory, error) {
		return networkview.BuildIPInventory(ctx, db, proxmoxService, npmService, netpolicysvc.DNSResolver())
	})
	netPolicySvc.SetGuestLister(func(ctx context.Context) ([]models.NetworkProxmoxGuestIP, error) {
		// Only the guests are read here: no name to look up.
		inv, err := networkview.BuildIPInventory(ctx, db, proxmoxService, npmService, nil)
		if err != nil {
			return nil, err
		}
		return inv.ProxmoxGuests, nil
	})

	registerPublicRoutes(r, authH, oidcH, db)
	registerPublicStatusPageRoutes(r, statusPageH, statusPageRateLimiter)
	registerMetricsRoute(r, cfg, db, wsH, notifHub)
	registerWSRoutes(r, wsH, cfg)
	registerAgentRoutes(r, db, cfg, agentH, logsH, wsH, agentRateLimiter)
	registerInventoryAgentRoutes(r, db, cfg, inventoryH, agentRateLimiter, inventoryRateLimiter)
	registerOpenAPIRoute(r)

	v1 := r.Group("/api/v1")
	v1.Use(SessionOrAPIKeyMiddleware(cfg, apiKeyService, apiKeyRateLimiter))
	v1.Use(cookies.CSRFMiddleware())
	v1.Use(handlers.HostScopeMiddleware(db, HostPermissionMiddleware(db, "viewer")))
	registerAuthRoutes(v1, authH)
	registerAPIKeyRoutes(v1, apiKeyH)
	registerWebLogsRoutes(v1, webLogsH)
	registerExposureRoutes(v1, exposureH)
	registerInventoryRoutes(v1, inventoryH)
	registerVulnWatchRoutes(v1, handlers.NewVulnWatchHandler(vulnWatchService))
	registerOAuthRoutes(r, v1, cfg, oauthSvc, authnService, oauthRateLimiter, oauthRegisterRateLimiter)
	registerMCPRoute(r, cfg, mcpserver.Sources{
		Inventory: inventoryH.Service(), Hosts: db, Containers: db, Alerts: db, UPS: upsService, Probes: uptimeService, Certs: sslService, Proxmox: db,
		Watch: vulnWatchService, WatchWriter: vulnWatchService, Pulls: pullService, PullWriter: pullService,
	}, oauthSvc, mcpRateLimiter)
	if logsH != nil {
		registerLogsRoutes(v1, logsH)
		registerLogDetectionRoutes(v1, handlers.NewLogDetectionHandler(logdetect.NewService(db, logstore.New(cfg.VictoriaLogsURL))))
	}
	registerHostRoutes(v1, hostH, agentH, discoveryH, db)
	registerDockerRoutes(v1, dockerH, systemH, networkH, agentH)
	registerAPTRoutes(v1, aptH)
	registerAuditRoutes(v1, auditH)
	registerAlertRoutes(v1, alertRulesH)
	registerNotifRoutes(v1, notifH)
	registerPushRoutes(v1, pushH)
	registerSettingsRoutes(v1, settingsH)
	registerConfigRoutes(v1, configH)
	registerTaskRoutes(v1, scheduledTaskH)
	registerMaintenanceRoutes(v1, maintenanceH)
	registerUserRoutes(v1, userH)
	registerGitWebhookRoutes(r, v1, gitWebhookH, webhookRateLimiter)
	registerReleaseTrackerRoutes(v1, releaseTrackerH)
	registerRunbookRoutes(v1, runbookH)
	registerProxmoxRoutes(v1, proxmoxH)
	registerHostPermissionRoutes(v1, hostPermH)
	registerHostGroupRoutes(v1, hostGroupsH)
	registerUptimeRoutes(v1, uptimeH)
	registerSSLRoutes(v1, sslH)
	registerNetPolicyRoutes(v1, netPolicyH)
	registerStatusPageRoutes(v1, statusPageH)
	registerBackupRoutes(v1, backupH)
	registerNPMRoutes(v1, npmH)
	registerUPSRoutes(v1, upsH)
	registerPullRequestRoutes(v1, pullsH)
	registerDashboardRoutes(v1, dashboardH)
	v1.GET("/dashboard/init", wsH.DashboardInit)
	v1.GET("/features", featuresH.Get)

	registerStaticFiles(r)

	cleanup := func() {
		ipRateLimiter.Stop()
		agentRateLimiter.Stop()
		inventoryRateLimiter.Stop()
		oauthRateLimiter.Stop()
		oauthRegisterRateLimiter.Stop()
		mcpRateLimiter.Stop()
		apiKeyRateLimiter.Stop()
		webhookRateLimiter.Stop()
		statusPageRateLimiter.Stop()
		stopDiscoverySweep()
	}
	return r, releaseTrackerH, proxmoxH, npmH, upsH, pullsH, cleanup
}

func registerPublicRoutes(r *gin.Engine, h *handlers.AuthHandler, oidcH *handlers.OIDCHandler, db *database.DB) {
	r.POST("/api/auth/login", h.Login)
	r.POST("/api/auth/refresh", h.RefreshToken)
	r.POST("/api/auth/logout", h.Logout)
	// OIDC / SSO public endpoints
	r.GET("/api/auth/oidc/status", oidcH.GetStatus)
	r.GET("/api/auth/oidc/login", oidcH.Login)
	r.GET("/api/auth/oidc/callback", oidcH.Callback)
	// WebAuthn login ceremony: alternative to submitting a TOTP code during the
	// MFA step, so it must be reachable before a session exists — each of these
	// re-verifies the password itself (see BeginWebAuthnLogin's doc comment).
	r.POST("/api/auth/webauthn/login/begin", h.BeginWebAuthnLogin)
	r.POST("/api/auth/webauthn/login/finish", h.FinishWebAuthnLogin)
	// Usernameless "conditional UI" passkey login: no password re-verification
	// up front (there's no username yet), the account is resolved from the
	// credential itself — see BeginDiscoverableLogin's doc comment.
	r.POST("/api/auth/webauthn/login/discoverable/begin", h.BeginDiscoverableWebAuthnLogin)
	r.POST("/api/auth/webauthn/login/discoverable/finish", h.FinishDiscoverableWebAuthnLogin)
	r.GET("/api/health", func(c *gin.Context) {
		if err := db.Ping(); err != nil {
			c.JSON(503, gin.H{"status": "degraded", "db": "unreachable", "error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"status": "ok", "db": "ok"})
	})
}

// registerMetricsRoute always mounts GET /metrics so that, when disabled, it
// answers 404 instead of falling through to the SPA's index.html (200). The
// handler enforces METRICS_ENABLED and the bearer token.
func registerMetricsRoute(r *gin.Engine, cfg *config.Config, db *database.DB, wsH *ws.WSHandler, notifHub *ws.NotificationHub) {
	if cfg.MetricsEnabled && cfg.MetricsToken == "" {
		slog.Warn("METRICS_ENABLED is true but METRICS_TOKEN is empty: /metrics stays disabled")
	}
	agentHub := wsH.GetAgentHub()
	metrics.SetSources(metrics.Sources{
		AgentsConnected: agentHub.Count,
		WSClients:       notifHub.Count,
		DBStats:         db.Stats,
	})
	r.GET("/metrics", metrics.Handler(cfg.MetricsEnabled, cfg.MetricsToken))
}

func registerWSRoutes(r *gin.Engine, h *ws.WSHandler, cfg *config.Config) {
	g := r.Group("/api/v1/ws")
	g.Use(WSTokenMiddleware(cfg))
	g.GET("/dashboard", h.Dashboard)
	g.GET("/hosts/:id", h.HostDetail)
	g.GET("/docker", h.Docker)
	g.GET("/network", h.Network)
	g.GET("/apt", h.Apt)
	g.GET("/ups", h.UPS)
	g.GET("/commands/stream/:command_id", h.CommandStream)
	g.GET("/proxmox/console/:guest_id", h.ProxmoxConsole)
	g.GET("/proxmox/vnc/:guest_id", h.ProxmoxVNC)
	g.GET("/notifications", h.NotificationStream)
}

func registerAgentRoutes(r *gin.Engine, db *database.DB, cfg *config.Config, h *handlers.AgentHandler, logsH *handlers.LogsHandler, wsH *ws.WSHandler, rl *IPRateLimiter) {
	g := r.Group("/api/agent")
	g.Use(RateLimiterMiddleware(rl))
	g.Use(APIKeyMiddleware(db, cfg))
	g.POST("/report", h.ReceiveReport)
	g.POST("/command/result", h.ReportCommandResult)
	g.POST("/command/stream", h.StreamCommandOutput)
	g.POST("/apt-status", h.ReceiveAptStatus)
	g.POST("/restic-status", h.ReceiveResticStatus)
	g.POST("/audit", h.LogAuditAction)
	if logsH != nil {
		g.POST("/logs", logsH.ReceiveLogs)
	} else {
		g.POST("/logs", handlers.LogsDisabled)
	}
	// Optional low-latency command push channel — see ws.WSHandler.AgentChannel.
	g.GET("/ws", wsH.AgentChannel)
}

func registerAuthRoutes(g *gin.RouterGroup, h *handlers.AuthHandler) {
	g.GET("/auth/profile", h.GetProfile)
	g.POST("/auth/change-password", h.ChangePassword)
	g.GET("/auth/login-events", h.GetLoginEvents)
	g.GET("/auth/login-events/admin", h.GetAllLoginEventsAdmin)
	g.POST("/auth/revoke-all-sessions", h.RevokeAllSessions)
	g.GET("/auth/mfa/status", h.GetMFAStatus)
	g.POST("/auth/mfa/setup", h.SetupMFA)
	g.POST("/auth/mfa/verify", h.VerifyMFA)
	g.POST("/auth/mfa/disable", h.DisableMFA)
	g.GET("/auth/security", h.GetSecuritySummary)
	g.DELETE("/auth/blocked-ips/:ip", h.UnblockIP)
	g.GET("/auth/webauthn/credentials", h.ListWebAuthnCredentials)
	g.POST("/auth/webauthn/register/begin", h.BeginWebAuthnRegistration)
	g.POST("/auth/webauthn/register/finish", h.FinishWebAuthnRegistration)
	g.DELETE("/auth/webauthn/credentials/:id", h.DeleteWebAuthnCredential)
}

// registerAPIKeyRoutes: every user manages their own keys under /auth (closed
// to API keys, like the rest of /auth); admins also list every key and may
// revoke any of them through the same DELETE route.
func registerAPIKeyRoutes(g *gin.RouterGroup, h *handlers.APIKeyHandler) {
	g.GET("/auth/api-keys", h.ListMine)
	g.POST("/auth/api-keys", h.Create)
	g.DELETE("/auth/api-keys/:id", h.Revoke)

	admin := g.Group("")
	admin.Use(AdminOnlyMiddleware())
	admin.GET("/api-keys", h.ListAll)
}

// registerExposureRoutes: the per-host surface/findings are viewer-level like the
// other host tabs; acknowledging is Operator+ on the finding's host (checked in
// the handler, since :id there is the finding id, not the host id).
func registerExposureRoutes(g *gin.RouterGroup, h *handlers.ExposureHandler) {
	hostViewer := g.Group("/hosts/:id/exposure")
	hostViewer.GET("/surface", h.GetHostSurface)
	hostViewer.GET("/findings", h.GetHostFindings)

	g.GET("/exposure/findings", h.ListFindings)
	g.GET("/exposure/summary", h.GetSummary)
	g.POST("/exposure/findings/:id/ack", h.Acknowledge)
	g.DELETE("/exposure/findings/:id/ack", h.Unacknowledge)
}

// registerInventoryAgentRoutes: an inventory token opens the first route and
// nothing else; the second one trades a host's agent key for such a token.
func registerInventoryAgentRoutes(r *gin.Engine, db *database.DB, cfg *config.Config, h *handlers.InventoryHandler, ipLimiter, targetLimiter *IPRateLimiter) {
	r.POST("/api/agent/inventory", RateLimiterMiddleware(ipLimiter), InventoryTokenMiddleware(h.Service(), targetLimiter), h.Receive)
	r.POST("/api/agent/inventory/token", RateLimiterMiddleware(ipLimiter), APIKeyMiddleware(db, cfg), h.Enroll)
}

// registerInventoryRoutes: reads are limited to the hosts the caller may see;
// tokens and standalone machines are managed by administrators.
func registerInventoryRoutes(g *gin.RouterGroup, h *handlers.InventoryHandler) {
	g.GET("/inventory/targets", h.ListTargets)
	g.GET("/inventory/targets/:id", h.GetTarget)
	g.GET("/inventory/targets/:id/components", h.ListComponents)
	g.GET("/inventory/search", h.Search)
	g.GET("/inventory/changes", h.ListChanges)

	admin := g.Group("/inventory/agents")
	admin.Use(AdminOnlyMiddleware())
	admin.GET("", h.ListAgents)
	admin.POST("", h.CreateAgent)
	admin.DELETE("/:id", h.DeleteAgent)
	admin.POST("/:id/token", h.RenewToken)
	admin.DELETE("/:id/token", h.RevokeToken)
}

// registerVulnWatchRoutes: the security watch maps what is vulnerable, it is
// for administrators.
func registerVulnWatchRoutes(g *gin.RouterGroup, h *handlers.VulnWatchHandler) {
	admin := g.Group("/security/watch")
	admin.Use(AdminOnlyMiddleware())
	admin.GET("/summary", h.Summary)
	admin.GET("/items", h.Items)
	admin.GET("/targets", h.Targets)
	admin.PUT("/items/:id/decision", h.PutDecision)
	admin.DELETE("/items/:id/decision", h.DeleteDecision)
	admin.PUT("/items/:id/comment", h.PutComment)
	admin.DELETE("/items/:id", h.DeleteItem)
	admin.GET("/runs", h.Runs)
	admin.GET("/context", h.GetContext)
	admin.PUT("/context", h.PutContext)
}

// registerPullRequestRoutes: pull requests may come from private repositories,
// and the connections open them; for administrators.
func registerPullRequestRoutes(g *gin.RouterGroup, h *handlers.PullRequestsHandler) {
	admin := g.Group("/pull-requests")
	admin.Use(AdminOnlyMiddleware())
	admin.GET("/overview", h.Overview)
	admin.GET("/items", h.List)
	admin.GET("/items/:id", h.Get)
	admin.POST("/refresh", h.Refresh)
	admin.POST("/github/manifest", h.StartConnection)
	admin.POST("/github/conversions", h.CompleteConnection)
	admin.POST("/github/installations", h.CompleteInstallation)
	admin.GET("/accounts/:id/repositories", h.AccountRepositories)
	admin.PUT("/accounts/:id/repositories", h.SelectRepositories)
	admin.PUT("/accounts/:id/token", h.SetToken)
	admin.DELETE("/accounts/:id", h.DeleteAccount)
	admin.POST("/repositories", h.AddRepository)
	admin.PATCH("/repositories/:id", h.UpdateRepository)
	admin.DELETE("/repositories/:id", h.RemoveRepository)
}

func registerLogsRoutes(g *gin.RouterGroup, h *handlers.LogsHandler) {
	hostViewer := g.Group("/hosts/:id/logs")
	hostViewer.GET("", h.HostLogs)

	g.GET("/logs/search", h.SearchLogs)
	g.GET("/logs/hits", h.LogHits)

	admin := g.Group("/logs")
	admin.Use(AdminOnlyMiddleware())
	admin.GET("/status", h.Status)
}

func registerLogDetectionRoutes(g *gin.RouterGroup, h *handlers.LogDetectionHandler) {
	admin := g.Group("/log-detection-rules")
	admin.Use(AdminOnlyMiddleware())
	admin.GET("", h.List)
	admin.POST("", h.Create)
	admin.PUT("/:key", h.Update)
	admin.DELETE("/:key", h.Delete)
}

func registerWebLogsRoutes(g *gin.RouterGroup, h *handlers.WebLogsHandler) {
	g.GET("/security/web-logs", h.GetWebLogsSummary)
	g.GET("/security/web-logs/timeseries", h.GetWebLogsTimeseries)
	g.GET("/security/web-logs/live", h.GetWebLogsLive)
	g.GET("/security/web-logs/ip/:ip", h.GetWebLogsIPTimeline)
	g.POST("/security/web-logs/ip/:ip/decisions", h.BlockCrowdSecIP)
	g.DELETE("/security/web-logs/ip/:ip/decisions", h.UnblockCrowdSecIP)
	g.GET("/security/web-logs/domain/:domain", h.GetWebLogsDomainDetails)
}

func registerHostRoutes(g *gin.RouterGroup, h *handlers.HostHandler, agentH *handlers.AgentHandler, discoveryH *handlers.DiscoveryHandler, db *database.DB) {
	g.GET("/hosts", h.ListHosts)
	g.POST("/hosts", h.RegisterHost)
	g.POST("/hosts/bulk", h.RegisterHostsBulk)
	g.POST("/hosts/discover", discoveryH.Scan)
	g.GET("/discovery/limits", discoveryH.Limits)
	g.POST("/discovery/arp", discoveryH.StartARP)
	g.POST("/discovery/port-scan", discoveryH.StartPortScan)
	g.POST("/discovery/snmp", discoveryH.StartSNMP)
	g.GET("/discovery/jobs/:id", discoveryH.GetJob)
	g.POST("/discovery/jobs/:id/cancel", discoveryH.CancelJob)
	g.GET("/metrics/summary", agentH.GetMetricsSummary)

	// Per-host reads (viewer level: handlers.HostScopeMiddleware).
	hostViewer := g.Group("/hosts/:id")
	hostViewer.GET("", h.GetHost)
	hostViewer.GET("/dashboard", h.GetHostDashboard)
	hostViewer.GET("/metrics/history", agentH.GetMetricsHistory)
	hostViewer.GET("/metrics/aggregated", agentH.GetMetricsAggregated)
	hostViewer.GET("/disk/metrics", h.GetDiskMetrics)
	hostViewer.GET("/disk/metrics/history", h.GetDiskMetricsHistory)
	hostViewer.GET("/disk/metrics/aggregated", h.GetDiskMetricsAggregated)
	hostViewer.GET("/disk/health", h.GetDiskHealth)
	hostViewer.GET("/network/flows", h.GetNetworkFlows)
	hostViewer.GET("/network/flows/history", h.GetNetworkFlowsHistory)
	hostViewer.GET("/network/flows/summary", h.GetNetworkFlowsSummary)
	hostViewer.GET("/complete", h.GetHostComplete)
	hostViewer.GET("/exposure", h.GetHostExposure)

	// Write operations on hosts require operator level.
	hostOperator := g.Group("/hosts/:id")
	hostOperator.Use(HostPermissionMiddleware(db, "operator"))
	hostOperator.PATCH("", h.UpdateHost)
	hostOperator.DELETE("", h.DeleteHost)
	hostOperator.POST("/rotate-key", h.RotateAPIKey)
	hostOperator.POST("/agent/update", h.TriggerAgentUpdate)
}

func registerHostPermissionRoutes(g *gin.RouterGroup, h *handlers.HostPermissionHandler) {
	// Admin-only: manage per-host permissions
	admin := g.Group("")
	admin.Use(AdminOnlyMiddleware())
	admin.GET("/hosts/:id/permissions", h.ListHostPermissions)
	admin.PUT("/hosts/:id/permissions/:username", h.SetHostPermission)
	admin.DELETE("/hosts/:id/permissions/:username", h.DeleteHostPermission)
	// Any authenticated user: view own permissions
	g.GET("/auth/host-permissions", h.GetMyHostPermissions)
}

func registerDockerRoutes(g *gin.RouterGroup, dockerH *handlers.DockerHandler, systemH *handlers.SystemHandler, networkH *handlers.NetworkHandler, agentH *handlers.AgentHandler) {
	g.GET("/hosts/:id/containers", dockerH.ListContainers)
	g.GET("/hosts/:id/commands/history", agentH.GetHostCommandHistory)
	g.GET("/hosts/:id/compose-projects", dockerH.ListHostComposeProjects)
	g.GET("/docker/containers", dockerH.ListAllContainers)
	g.GET("/docker/compose", dockerH.ListComposeProjects)
	g.POST("/docker/command", dockerH.SendDockerCommand)
	g.POST("/system/journalctl", systemH.SendJournalCommand)
	g.POST("/system/service", systemH.SendSystemdCommand)
	g.POST("/system/processes", systemH.SendProcessesCommand)
	g.GET("/network", networkH.GetNetworkSnapshot)
	g.GET("/network/topology", networkH.GetTopologySnapshot)
	g.GET("/network/config", networkH.GetTopologyConfig)
	g.PUT("/network/config", networkH.SaveTopologyConfig)
	g.GET("/network/ip-inventory", networkH.GetIPInventory)
}

func registerAPTRoutes(g *gin.RouterGroup, h *handlers.AptHandler) {
	g.GET("/hosts/:id/apt", h.GetAptStatus)
	g.GET("/apt/summary", h.GetCVESummary)
	g.POST("/apt/command", h.SendCommand)
	g.POST("/hosts/:id/apt/repositories/fix", h.FixRepository)

	// Unattended-upgrades
	g.GET("/hosts/:id/apt/unattended-upgrades", h.GetUUStatus)
	g.PUT("/hosts/:id/apt/unattended-upgrades", h.ConfigureUU)
	g.POST("/hosts/:id/apt/unattended-upgrades/install", h.InstallUU)
	g.POST("/hosts/:id/apt/unattended-upgrades/run-now", h.RunUUNow)
	g.GET("/hosts/:id/apt/unattended-upgrades/runs", h.GetUURuns)
}

func registerAuditRoutes(g *gin.RouterGroup, h *handlers.AuditHandler) {
	g.GET("/audit/logs", h.GetAuditLogs)
	g.GET("/audit/logs/export", h.ExportAuditLogs)
	g.GET("/audit/logs/me", h.GetMyAuditLogs)
	g.GET("/audit/logs/host/:host_id", h.GetAuditLogsByHost)
	g.GET("/audit/logs/user/:username", h.GetAuditLogsByUser)
	g.GET("/audit/commands", h.GetCommandsHistory)
	g.GET("/commands/:id", h.GetCommandByID)
	g.POST("/commands/:id/cancel", h.CancelCommand)
	g.GET("/hosts/:id/timeline", h.GetHostTimeline)
}

func registerNotifRoutes(g *gin.RouterGroup, h *handlers.NotificationsHandler) {
	g.GET("/notifications", h.GetNotifications)
	g.POST("/notifications/mark-read", h.MarkRead)
}

func registerPushRoutes(g *gin.RouterGroup, h *handlers.PushHandler) {
	g.GET("/push/vapid-public-key", h.GetVapidPublicKey)
	g.POST("/push/subscribe", h.Subscribe)
	g.DELETE("/push/subscribe", h.Unsubscribe)
}

func registerAlertRoutes(g *gin.RouterGroup, rulesH *handlers.AlertRulesHandler) {
	// Hostperm-filtered reads: any authenticated user. Each handler resolves
	// the caller's scope itself (callerScope, host_authz.go) —
	// admins and users with no host_permissions rows see everything,
	// restricted users only see items scoped to their granted hosts.
	g.GET("/alerts/incidents", rulesH.ListIncidents)
	g.GET("/alert-rules", rulesH.ListAlertRules)
	g.GET("/alert-rule-templates", rulesH.ListAlertRuleTemplates)

	admin := g.Group("")
	admin.Use(AdminOnlyMiddleware())
	admin.POST("/alerts/incidents/:id/resolve", rulesH.ResolveIncident)
	admin.POST("/alerts/incidents/:id/ack", rulesH.AcknowledgeIncident)
	admin.GET("/alert-rules/capabilities/agent", rulesH.GetAgentAlertRuleCapabilities)
	admin.GET("/alert-rules/capabilities/proxmox", rulesH.GetProxmoxAlertRuleCapabilities)
	admin.GET("/alert-rules/capabilities/synthetic", rulesH.GetSyntheticAlertRuleCapabilities)
	admin.GET("/alert-rules/capabilities/ups", rulesH.GetUPSAlertRuleCapabilities)
	admin.GET("/alert-rules/capabilities/docker", rulesH.GetDockerAlertRuleCapabilities)
	admin.GET("/hosts/:id/capabilities", rulesH.GetHostAlertMetrics)
	admin.GET("/alert-rules/:id", rulesH.GetAlertRule)
	admin.POST("/alert-rules", rulesH.CreateAlertRule)
	admin.PATCH("/alert-rules/:id", rulesH.UpdateAlertRule)
	admin.DELETE("/alert-rules/:id", rulesH.DeleteAlertRule)
	admin.POST("/alert-rules/test", rulesH.TestAlertRule)
	admin.POST("/alert-rules/test/logs", rulesH.TestAlertRuleLogs)
	admin.GET("/alert-rule-templates/:id", rulesH.GetAlertRuleTemplate)
	admin.POST("/alert-rule-templates", rulesH.CreateAlertRuleTemplate)
	admin.PATCH("/alert-rule-templates/:id", rulesH.UpdateAlertRuleTemplate)
	admin.DELETE("/alert-rule-templates/:id", rulesH.DeleteAlertRuleTemplate)
	admin.POST("/alert-rule-templates/:id/apply", rulesH.ApplyAlertRuleTemplate)
}

func registerSettingsRoutes(g *gin.RouterGroup, h *handlers.SettingsHandler) {
	g.GET("/settings", h.GetSettings)
	g.PUT("/settings", h.UpdateSettings)
	g.POST("/settings/test-smtp", h.TestSmtp)
	g.POST("/settings/test-ntfy", h.TestNtfy)
	g.POST("/settings/test-webhook/:provider", h.TestWebhook)
	g.POST("/settings/cleanup-metrics", h.CleanupMetrics)
	g.POST("/settings/cleanup-audit", h.CleanupAuditLogs)
}

func registerConfigRoutes(g *gin.RouterGroup, h *handlers.ConfigHandler) {
	g.GET("/config", h.GetConfig)
	g.PUT("/config", h.UpdateConfigBulk)
	g.PUT("/config/:key", h.UpdateConfigKey)
	g.DELETE("/config/:key", h.ResetConfigKey)
}

func registerTaskRoutes(g *gin.RouterGroup, h *handlers.ScheduledTaskHandler) {
	g.GET("/scheduled-tasks", h.ListAllScheduledTasks)
	g.GET("/hosts/:id/scheduled-tasks", h.ListScheduledTasks)
	g.POST("/hosts/:id/scheduled-tasks", h.CreateScheduledTask)
	g.GET("/hosts/:id/custom-tasks", h.GetCustomTasks)
	g.POST("/hosts/:id/custom-tasks/:taskId/run", h.RunCustomTask)
	g.GET("/hosts/:id/tasks-yaml", h.GetTasksConfigYAML)
	g.PUT("/scheduled-tasks/:id", h.UpdateScheduledTask)
	g.DELETE("/scheduled-tasks/:id", h.DeleteScheduledTask)
	g.POST("/scheduled-tasks/:id/run", h.RunScheduledTask)
	g.GET("/scheduled-tasks/:id/executions", h.GetScheduledTaskExecutions)
}

func registerMaintenanceRoutes(g *gin.RouterGroup, h *handlers.MaintenanceWindowHandler) {
	// List/read: any authenticated user, same as scheduled tasks' list routes.
	// CreateMaintenanceWindow and DeleteMaintenanceWindow enforce Operator+ on
	// the target host themselves (requireHostAccess, host_authz.go) — the
	// window's host is resolved first in Delete since :id is the window id,
	// not the host id, same lookup-then-check shape as scheduled tasks'
	// Update/Delete.
	g.GET("/maintenance-windows", h.ListAllMaintenanceWindows)
	g.GET("/hosts/:id/maintenance-windows", h.ListMaintenanceWindowsForHost)
	g.POST("/hosts/:id/maintenance-windows", h.CreateMaintenanceWindow)
	g.DELETE("/maintenance-windows/:id", h.DeleteMaintenanceWindow)

	admin := g.Group("")
	admin.Use(AdminOnlyMiddleware())
	admin.POST("/maintenance-windows/global", h.CreateGlobalMaintenanceWindow)
}

func registerUserRoutes(g *gin.RouterGroup, h *handlers.UserHandler) {
	g.GET("/users", h.ListUsers)
	g.POST("/users", h.CreateUser)
	g.PATCH("/users/:id/role", h.UpdateUserRole)
	g.DELETE("/users/:id", h.DeleteUser)
	g.PUT("/users/:id/mcp-access", h.SetMCPAccess)
}

func registerGitWebhookRoutes(r *gin.Engine, g *gin.RouterGroup, h *handlers.GitWebhookHandler, webhookRL *IPRateLimiter) {
	g.GET("/webhooks/git", h.ListWebhooks)
	g.POST("/webhooks/git", h.CreateWebhook)
	g.GET("/webhooks/git/:id", h.GetWebhook)
	g.PUT("/webhooks/git/:id", h.UpdateWebhook)
	g.DELETE("/webhooks/git/:id", h.DeleteWebhook)
	g.POST("/webhooks/git/:id/regenerate-secret", h.RegenerateSecret)
	g.GET("/webhooks/git/:id/executions", h.GetWebhookExecutions)
	// Public receiver — HMAC-authenticated, no JWT, dedicated stricter rate limit.
	recv := r.Group("/api/v1/webhooks/git")
	recv.Use(RateLimiterMiddleware(webhookRL))
	recv.POST("/:id/receive", h.ReceiveWebhook)
}

func registerReleaseTrackerRoutes(g *gin.RouterGroup, h *handlers.ReleaseTrackerHandler) {
	g.GET("/release-trackers", h.List)
	g.POST("/release-trackers", h.Create)
	g.POST("/release-trackers/bulk", h.CreateBulk)
	g.GET("/release-trackers/trackable-containers", h.ListTrackableContainers)
	g.GET("/release-trackers/pickable-containers", h.ListPickableContainers)
	g.GET("/release-trackers/:id", h.Get)
	g.PUT("/release-trackers/:id", h.Update)
	g.DELETE("/release-trackers/:id", h.Delete)
	g.POST("/release-trackers/:id/check-now", h.TriggerCheck)
	g.POST("/release-trackers/:id/run", h.Run)
	g.GET("/release-trackers/:id/executions", h.GetExecutions)
	g.GET("/release-trackers/:id/version-history", h.GetVersionHistory)

	g.GET("/registry-credentials", h.ListRegistryCredentials)
	g.POST("/registry-credentials", h.CreateRegistryCredential)
	g.PUT("/registry-credentials/:id", h.UpdateRegistryCredential)
	g.DELETE("/registry-credentials/:id", h.DeleteRegistryCredential)
}

// registerRunbookRoutes is admin-only: a runbook can name any host and chain
// several actions across the fleet in one go, a bigger blast radius than a
// single scheduled task (see handlers.RunbooksHandler's doc comment).
func registerRunbookRoutes(g *gin.RouterGroup, h *handlers.RunbooksHandler) {
	admin := g.Group("")
	admin.Use(AdminOnlyMiddleware())
	admin.GET("/runbooks", h.ListRunbooks)
	admin.POST("/runbooks", h.CreateRunbook)
	admin.GET("/runbooks/:id", h.GetRunbook)
	admin.PATCH("/runbooks/:id", h.UpdateRunbook)
	admin.DELETE("/runbooks/:id", h.DeleteRunbook)
	admin.POST("/runbooks/:id/run", h.RunRunbook)
	admin.GET("/runbooks/:id/executions", h.ListRunbookExecutions)
	admin.GET("/runbooks/:id/executions/:execution_id", h.GetRunbookExecution)
}

// registerHostGroupRoutes is admin-only: a group defines which hosts every
// alert rule targeting it covers.
func registerHostGroupRoutes(g *gin.RouterGroup, h *handlers.HostGroupsHandler) {
	admin := g.Group("")
	admin.Use(AdminOnlyMiddleware())
	admin.GET("/host-groups", h.List)
	admin.POST("/host-groups", h.Create)
	admin.PUT("/host-groups/:id", h.Update)
	admin.DELETE("/host-groups/:id", h.Delete)
}

func registerProxmoxRoutes(g *gin.RouterGroup, h *handlers.ProxmoxHandler) {
	// Summary & read-only data (all authenticated users)
	g.GET("/proxmox/summary", h.GetSummary)
	g.GET("/proxmox/firewall", h.GetFirewallOverview)
	g.GET("/proxmox/firewall/scope", h.GetFirewallScope)
	g.GET("/proxmox/firewall/changes", h.ListFirewallChanges)
	g.GET("/proxmox/firewall/evaluate", h.EvaluateFirewall)
	g.GET("/proxmox/firewall/macros", h.GetFirewallMacros)
	g.GET("/proxmox/nodes", h.ListNodes)
	g.GET("/proxmox/nodes/metrics", h.GetNodeMetricsSummary)
	g.GET("/proxmox/nodes/:id", h.GetNode)
	g.GET("/proxmox/nodes/:id/cpu-temp/history", h.GetNodeCPUTemperatureHistory)
	g.GET("/proxmox/nodes/:id/fan-rpm/history", h.GetNodeFanRPMHistory)
	g.GET("/proxmox/nodes/:id/sensor-source/candidates", h.ListNodeSensorSourceCandidates)
	g.GET("/proxmox/guests", h.ListGuests)
	g.GET("/proxmox/guests/:id/metrics", h.GetGuestMetricsSummary)
	g.GET("/proxmox/guests/:id/link", h.GetLinkByGuest)
	g.GET("/proxmox/guests/:id/exposure", h.GetGuestExposure)
	// Connection management — admin only
	proxmoxAdmin := g.Group("")
	proxmoxAdmin.Use(AdminOnlyMiddleware())
	proxmoxAdmin.GET("/proxmox/instances", h.ListConnections)
	proxmoxAdmin.POST("/proxmox/instances", h.CreateConnection)
	proxmoxAdmin.GET("/proxmox/instances/:id", h.GetConnection)
	proxmoxAdmin.PUT("/proxmox/instances/:id", h.UpdateConnection)
	proxmoxAdmin.DELETE("/proxmox/instances/:id", h.DeleteConnection)
	proxmoxAdmin.POST("/proxmox/instances/test", h.TestConnection)
	proxmoxAdmin.POST("/proxmox/instances/:id/test", h.TestConnectionByID)
	proxmoxAdmin.POST("/proxmox/instances/:id/poll-now", h.PollNow)
	proxmoxAdmin.PUT("/proxmox/nodes/:id/sensor-source", h.UpdateNodeSensorSource)
	// Guest power actions (start/shutdown/reboot) — admin only: this can power
	// off a running VM/CT directly, so it's gated at the app layer too, not
	// just by the PVE token's own Sys.Modify scope.
	proxmoxAdmin.POST("/proxmox/guests/:id/action", h.GuestAction)
	// Firewall rule writes — admin only and audited: a bad rule can cut
	// access to a guest or to Proxmox itself.
	proxmoxAdmin.POST("/proxmox/firewall/rules", h.CreateFirewallRule)
	proxmoxAdmin.PUT("/proxmox/firewall/rules/:pos", h.UpdateFirewallRule)
	proxmoxAdmin.DELETE("/proxmox/firewall/rules/:pos", h.DeleteFirewallRule)
	proxmoxAdmin.POST("/proxmox/firewall/preview", h.PreviewFirewallRule)
	proxmoxAdmin.PUT("/proxmox/firewall/options", h.UpdateFirewallOptions)
	proxmoxAdmin.POST("/proxmox/firewall/aliases", h.FirewallAlias)
	proxmoxAdmin.PUT("/proxmox/firewall/aliases", h.FirewallAlias)
	proxmoxAdmin.DELETE("/proxmox/firewall/aliases", h.FirewallAlias)
	proxmoxAdmin.POST("/proxmox/firewall/ipsets", h.FirewallIPSet)
	proxmoxAdmin.DELETE("/proxmox/firewall/ipsets", h.FirewallIPSet)
	proxmoxAdmin.POST("/proxmox/firewall/ipsets/:set/entries", h.FirewallIPSetEntry)
	proxmoxAdmin.PUT("/proxmox/firewall/ipsets/:set/entries", h.FirewallIPSetEntry)
	proxmoxAdmin.DELETE("/proxmox/firewall/ipsets/:set/entries", h.FirewallIPSetEntry)
	proxmoxAdmin.POST("/proxmox/firewall/groups", h.FirewallGroup)
	proxmoxAdmin.DELETE("/proxmox/firewall/groups", h.FirewallGroup)
	// Every other Proxmox mutation (link management, node service actions,
	// apt refresh, guest migration) is admin-only for the same reason; reads
	// below stay open to any authenticated user. All of them write an
	// audit_logs entry (see proxmoxsvc.Service.audit).
	proxmoxAdmin.POST("/proxmox/links", h.CreateLink)
	proxmoxAdmin.PUT("/proxmox/links/:id", h.UpdateLink)
	proxmoxAdmin.DELETE("/proxmox/links/:id", h.DeleteLink)
	proxmoxAdmin.POST("/proxmox/nodes/:id/services/:service/:action", h.NodeServiceAction)
	proxmoxAdmin.POST("/proxmox/nodes/:id/apt-refresh", h.RefreshNodeApt)
	proxmoxAdmin.POST("/proxmox/nodes/:id/guests/:vmid/migrate", h.MigrateGuest)
	// Guest ↔ host link reads
	g.GET("/proxmox/links", h.ListLinks)
	g.GET("/proxmox/links/:id", h.GetLink)
	// Per-host Proxmox link lookup + candidate guests for manual linking
	g.GET("/hosts/:id/proxmox-link", h.GetLinkByHost)
	g.GET("/hosts/:id/proxmox-candidates", h.ListLinkCandidates)
	g.GET("/hosts/:id/proxmox-disks", h.GetHostProxmoxDisks)

	// Extended read-only data (tasks, backups, disks)
	g.GET("/proxmox/tasks", h.ListTasks)
	g.GET("/proxmox/nodes/:id/tasks", h.ListNodeTasks)
	g.GET("/proxmox/nodes/:id/disks", h.ListNodeDisks)
	g.GET("/proxmox/backup-jobs", h.ListBackupJobs)
	g.GET("/proxmox/backup-runs", h.ListBackupRuns)

	// Node live data (proxied from PVE, not cached in DB)
	g.GET("/proxmox/nodes/:id/status", h.GetNodeStatus)
	g.GET("/proxmox/nodes/:id/syslog", h.GetNodeSyslog)
	g.GET("/proxmox/nodes/:id/tasks/:upid/log", h.GetTaskLog)
	g.GET("/proxmox/nodes/:id/rrd", h.GetNodeRRD)

	// Node services (list requires Sys.Audit; actions are admin-only, registered above)
	g.GET("/proxmox/nodes/:id/services", h.ListNodeServices)

	// Guest network interfaces (live — VM via QEMU agent, LXC native)
	g.GET("/proxmox/nodes/:id/guest-networks", h.GetNodeGuestNetworks)
	// Guest ↔ NPM domain correlation (live IP matched against npm_proxy_hosts.forward_host)
	g.GET("/proxmox/nodes/:id/guest-exposure", h.GetNodeGuestExposure)
}

func registerUptimeRoutes(g *gin.RouterGroup, h *handlers.UptimeHandler) {
	// Read endpoints: any authenticated user
	g.GET("/uptime/probes", h.List)
	g.GET("/uptime/probes/:id", h.Get)
	g.GET("/uptime/probes/:id/history", h.History)
	g.GET("/uptime/probes/:id/history/buckets", h.HistoryBuckets)
	g.GET("/uptime/probes/:id/stats", h.Stats)
	g.GET("/uptime/sla", h.SLA)
	g.GET("/uptime/board", h.Board)

	// Write endpoints: admin only
	admin := g.Group("")
	admin.Use(AdminOnlyMiddleware())
	admin.POST("/uptime/probes", h.Create)
	admin.PUT("/uptime/probes/:id", h.Update)
	admin.DELETE("/uptime/probes/:id", h.Delete)
	admin.POST("/uptime/probes/:id/check-now", h.CheckNow)
}

// registerPublicStatusPageRoutes mounts the unauthenticated, read-only status
// page: the SPA entry point and its dedicated JSON endpoint, both answering
// 404 while the page is disabled, behind their own rate limiter.
func registerPublicStatusPageRoutes(r *gin.Engine, h *handlers.StatusPageHandler, rl *IPRateLimiter) {
	r.GET("/api/public/status", RateLimiterMiddleware(rl), h.Public)
	r.GET("/status", RateLimiterMiddleware(rl), h.Page)
}

// registerStatusPageRoutes mounts the admin configuration of the status page.
func registerStatusPageRoutes(g *gin.RouterGroup, h *handlers.StatusPageHandler) {
	admin := g.Group("")
	admin.Use(AdminOnlyMiddleware())
	admin.GET("/status-page", h.GetConfig)
	admin.PUT("/status-page", h.UpdateConfig)
}

func registerDashboardRoutes(g *gin.RouterGroup, h *handlers.DashboardHandler) {
	g.GET("/dashboard/attention", h.Attention)
}

func registerNetPolicyRoutes(g *gin.RouterGroup, h *handlers.NetPolicyHandler) {
	g.GET("/network/policy", h.Overview)
	g.GET("/network/policy/seed", h.SeedProposals)
	g.GET("/network/policy/npm", h.NPMStatus)
	g.GET("/network/policy/compliance", h.Compliance)

	admin := g.Group("")
	admin.Use(AdminOnlyMiddleware())
	admin.POST("/network/policy/seed/import", h.ImportSeed)
	admin.POST("/network/policy/npm/sync", h.SyncNPM)
	admin.POST("/network/policy/compliance/ack", h.AckFinding)
	admin.DELETE("/network/policy/compliance/ack", h.UnackFinding)
	admin.POST("/network/policy/zones", h.CreateZone)
	admin.PUT("/network/policy/zones/:key", h.UpdateZone)
	admin.DELETE("/network/policy/zones/:key", h.DeleteZone)
	admin.POST("/network/policy/zones/:key/members", h.AddMember)
	admin.DELETE("/network/policy/zones/:key/members/:member_id", h.RemoveMember)
	admin.POST("/network/policy/flows", h.CreateFlow)
	admin.PUT("/network/policy/flows/:id", h.UpdateFlow)
	admin.POST("/network/policy/flows/:id/approve", h.ApproveFlow)
	admin.DELETE("/network/policy/flows/:id", h.DeleteFlow)
}

func registerSSLRoutes(g *gin.RouterGroup, h *handlers.SSLHandler) {
	g.GET("/ssl/certificates", h.List)
	g.GET("/ssl/certificates/:id", h.Get)
	g.GET("/ssl/certificates/:id/history", h.History)

	admin := g.Group("")
	admin.Use(AdminOnlyMiddleware())
	admin.POST("/ssl/certificates", h.Create)
	admin.PUT("/ssl/certificates/:id", h.Update)
	admin.DELETE("/ssl/certificates/:id", h.Delete)
	admin.POST("/ssl/certificates/:id/check-now", h.CheckNow)
}

func registerBackupRoutes(g *gin.RouterGroup, h *handlers.BackupHandler) {
	g.GET("/hosts/:id/backup", h.GetStatus)
	g.GET("/hosts/:id/backup/runs", h.ListRuns)
	g.GET("/hosts/:id/backup/profiles", h.GetProfiles)
	g.GET("/hosts/:id/backup/groups", h.GetGroups)
	g.GET("/backup/runs/:runId", h.GetRun)
	g.POST("/hosts/:id/backup/run", h.RunBackup)
}

func registerNPMRoutes(g *gin.RouterGroup, h *handlers.NPMHandler) {
	// Read endpoints: any authenticated user
	g.GET("/npm/connections", h.ListConnections)
	g.GET("/npm/connections/:id/proxy-hosts", h.ListProxyHosts)
	g.GET("/npm/proxy-hosts", h.ListAllProxyHosts)

	// Write endpoints: admin only
	admin := g.Group("")
	admin.Use(AdminOnlyMiddleware())
	admin.POST("/npm/connections", h.CreateConnection)
	admin.PUT("/npm/connections/:id", h.UpdateConnection)
	admin.DELETE("/npm/connections/:id", h.DeleteConnection)
	admin.POST("/npm/connections/test", h.TestConnection)
	admin.POST("/npm/connections/:id/refresh-now", h.RefreshNow)
	admin.PATCH("/npm/proxy-hosts/:id", h.UpdateProxyHost)
	admin.PATCH("/npm/proxy-hosts/:id/npm-enabled", h.SetNPMEnabled)
}

// registerUPSRoutes: everyone sees the state of the UPS (the machines they feed
// are limited to those the caller may see); the upsd servers and every change
// are for administrators.
func registerUPSRoutes(g *gin.RouterGroup, h *handlers.UPSHandler) {
	g.GET("/ups", h.List)
	g.GET("/ups/:id", h.Get)
	g.GET("/ups/:id/events", h.Events)
	g.GET("/ups/:id/history", h.History)
	g.GET("/hosts/:id/ups", h.ListByHost)

	admin := g.Group("/ups")
	admin.Use(AdminOnlyMiddleware())
	admin.GET("/connections", h.ListConnections)
	admin.POST("/connections", h.CreateConnection)
	admin.POST("/connections/test", h.TestConnection)
	admin.PUT("/connections/:id", h.UpdateConnection)
	admin.DELETE("/connections/:id", h.DeleteConnection)
	admin.POST("/connections/:id/test", h.TestConnectionByID)
	admin.POST("/connections/:id/poll-now", h.PollNow)
	admin.PUT("/:id/hosts", h.SetHosts)
	admin.DELETE("/:id", h.Delete)
	admin.GET("/:id/controls", h.Controls)
	admin.POST("/:id/commands", h.RunCommand)
	admin.PUT("/:id/variables", h.SetVariable)
}

type assetCacheWriter struct {
	gin.ResponseWriter
	headerWritten bool
}

func (w *assetCacheWriter) WriteHeader(code int) {
	if !w.headerWritten {
		w.headerWritten = true
		if code == http.StatusOK || code == http.StatusNotModified {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *assetCacheWriter) Write(b []byte) (int, error) {
	if !w.headerWritten {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

// spaIndexPath is the SPA entry point, served for every non-API route.
const spaIndexPath = "./frontend/dist/index.html"

func registerStaticFiles(r *gin.Engine) {
	// Static hashed assets: cached for 1 year immutable ONLY on 200/304 (never on 404)
	assets := r.Group("/assets")
	assets.Use(func(c *gin.Context) {
		w := &assetCacheWriter{ResponseWriter: c.Writer}
		c.Writer = w
		c.Next()
	})
	assets.Static("", "./frontend/dist/assets")

	// Dynamic entry points (never cache HTML / service worker / manifest across upgrades)
	// Register both GET and HEAD so HEAD health/cache probes work accurately
	serveNoCacheFile := func(path string, filepath string) {
		handler := func(c *gin.Context) {
			c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
			c.Header("Pragma", "no-cache")
			c.Header("Expires", "0")
			c.File(filepath)
		}
		r.GET(path, handler)
		r.HEAD(path, handler)
	}

	serveNoCacheFile("/", spaIndexPath)
	serveNoCacheFile("/manifest.json", "./frontend/dist/manifest.json")
	serveNoCacheFile("/favicon.svg", "./frontend/dist/favicon.svg")
	serveNoCacheFile("/service-worker.js", "./frontend/dist/service-worker.js")

	r.NoRoute(func(c *gin.Context) {
		// API, OAuth and MCP routes that don't match should return 404 JSON, not
		// HTML: a client probing /.well-known must not take the page for an answer.
		if isMachinePath(c.Request.URL.Path) {
			c.JSON(http.StatusNotFound, gin.H{"error": "endpoint not found", "code": "NOT_FOUND"})
			return
		}
		c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
		c.Header("Pragma", "no-cache")
		c.Header("Expires", "0")
		c.File(spaIndexPath)
	})
}

// logDetectionRulesFor lists enabled detection rules for the alert-rule
// catalog, or nil when centralized logs are off (no counts would ever exist).
func logDetectionRulesFor(cfg *config.Config, db *database.DB) func(ctx context.Context) []models.LogDetectionRule {
	if !cfg.LogsEnabled {
		return nil
	}
	return func(ctx context.Context) []models.LogDetectionRule {
		all, err := db.ListLogDetectionRules(ctx)
		if err != nil {
			return nil
		}
		enabled := all[:0]
		for _, r := range all {
			if r.Enabled {
				enabled = append(enabled, r)
			}
		}
		return enabled
	}
}
