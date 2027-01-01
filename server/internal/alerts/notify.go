package alerts

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/dispatch"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/notify"
	"github.com/serversupervisor/server/internal/services/notifychannels"
	"github.com/serversupervisor/server/internal/services/push"
)

// globalMetricSubjects names what a count over every site speaks of: the sites
// that are down, or the certificates that end first. Nil for any other metric.
func globalMetricSubjects(ctx context.Context, db *database.DB, metric string) []string {
	var names []string
	var err error
	switch metric {
	case "uptime_down_count":
		names, err = db.ListDownProbeNames(ctx)
	case "ssl_min_days_remaining":
		names, err = db.ListSoonestSSLCertificateNames(ctx)
	}
	if err != nil {
		slog.WarnContext(ctx, "alerts: failed to name the sites of an alert", slog.String("metric", metric), slog.Any("err", err))
	}
	return names
}

// maxNamedSubjects keeps a message readable when many sites are concerned.
const maxNamedSubjects = 10

func joinSubjects(names []string) string {
	if extra := len(names) - maxNamedSubjects; extra > 0 {
		return fmt.Sprintf("%s et %d de plus", strings.Join(names[:maxNamedSubjects], ", "), extra)
	}
	return strings.Join(names, ", ")
}

func subjectsMessage(metric string, value float64, names []string) string {
	list := joinSubjects(names)
	if metric == "ssl_min_days_remaining" {
		return fmt.Sprintf("Certificat à renouveler, %.0f j restants : %s", value, list)
	}
	return fmt.Sprintf("Disponibilité, %.0f en panne : %s", value, list)
}

func buildAlertMessage(rule models.AlertRule, host models.Host, value float64) string {
	if rule.Metric == "heartbeat_timeout" {
		totalSecs := int(value)
		if totalSecs >= 60 {
			return fmt.Sprintf("Agent silencieux sur %s depuis %dm%ds (dernier contact : %s)",
				host.Name, totalSecs/60, totalSecs%60, host.LastSeen.Local().Format("15:04:05"))
		}
		return fmt.Sprintf("Agent silencieux sur %s depuis %ds (dernier contact : %s)",
			host.Name, totalSecs, host.LastSeen.Local().Format("15:04:05"))
	}

	if models.IsUPSMetric(rule.Metric) {
		return upsAlertMessage(rule.Metric, host.Name)
	}

	// Format Proxmox metrics in French with scope information
	if isProxmoxMetric(rule.Metric) {
		metricLabel := rule.Metric
		switch rule.Metric {
		case "proxmox_storage_percent":
			metricLabel = "Stockage Proxmox"
		case "proxmox_node_cpu_percent":
			metricLabel = "CPU noeud Proxmox"
		case "proxmox_node_memory_percent":
			metricLabel = "RAM noeud Proxmox"
		case "proxmox_node_cpu_temperature":
			metricLabel = "Temp. CPU noeud Proxmox"
		case "proxmox_node_fan_rpm":
			metricLabel = "RPM ventilateurs noeud Proxmox"
		case "proxmox_guest_cpu_percent":
			metricLabel = "CPU VM/LXC Proxmox"
		case "proxmox_guest_memory_percent":
			metricLabel = "RAM VM/LXC Proxmox"
		case "proxmox_node_pending_updates":
			metricLabel = "Paquets APT en attente"
		case "proxmox_recent_failed_tasks_24h":
			metricLabel = "Tâches Proxmox échouées (24h)"
		case "proxmox_auth_failures_recent":
			metricLabel = "Echecs auth Proxmox (logs)"
		case "proxmox_disk_failed_count":
			metricLabel = "Disques physiques en échec"
		case "proxmox_disk_min_wearout_percent":
			metricLabel = "Usure disque min"
		case "pve_firewall_findings_open":
			metricLabel = "Constats pare-feu Proxmox"
		case "pve_firewall_max_severity":
			metricLabel = "Gravité max pare-feu Proxmox"
		}
		switch rule.Metric {
		case "proxmox_node_pending_updates", "proxmox_recent_failed_tasks_24h", "proxmox_auth_failures_recent", "proxmox_disk_failed_count", "pve_firewall_findings_open", "pve_firewall_max_severity":
			return fmt.Sprintf("Alerte %s %s %.0f sur %s", metricLabel, rule.Operator, value, host.Name)
		case "proxmox_node_cpu_temperature":
			return fmt.Sprintf("Alerte %s %s %.1f°C sur %s", metricLabel, rule.Operator, value, host.Name)
		case "proxmox_node_fan_rpm":
			return fmt.Sprintf("Alerte %s %s %.0f RPM sur %s", metricLabel, rule.Operator, value, host.Name)
		default:
			return fmt.Sprintf("Alerte %s %s %.1f%% sur %s", metricLabel, rule.Operator, value, host.Name)
		}
	}

	return fmt.Sprintf("Alert %s %s %.2f on host %s (%s)", rule.Metric, rule.Operator, value, host.Name, host.ID)
}

func alertMetricUnit(metric string) string {
	switch metric {
	case "cpu", "memory", "disk":
		return "%"
	default:
		return ""
	}
}

// firedEvent builds the notifychannels.Event for a newly-fired (or re-fired)
// incident: smtp/ntfy/legacy-webhook/browser(WS+push) fanned out across
// whatever channels the rule is configured with. OnBrowser is left nil — the
// caller sets it, since it needs the incident ID and the live pusher.
func firedEvent(cfg *config.Config, rule models.AlertRule, host models.Host, value float64, incID int64, subjects []string) notifychannels.Event {
	msg := buildAlertMessage(rule, host, value)
	if len(subjects) > 0 {
		msg = subjectsMessage(rule.Metric, value, subjects)
	}

	smtpTo := rule.Actions.SMTPTo
	if smtpTo == "" {
		smtpTo = cfg.SMTPTo
	}

	ntfyURL := ntfyTopicURL(cfg.NotifyURL, rule.Actions.NtfyTopic)

	// SMTP gets the styled HTML template when it renders cleanly; every other
	// channel keeps the plain-text message (ntfy/webhook bodies aren't HTML).
	smtpBody := msg
	mail := alertEmailData(cfg, rule, host, value, incID)
	if len(subjects) > 0 {
		mail.HostName = joinSubjects(subjects)
	}
	if html, err := notify.RenderAlertEmail(mail); err != nil {
		slog.Warn("alerts: failed to render HTML alert email, falling back to plain text", slog.Any("err", err))
	} else {
		smtpBody = html
	}

	pushBody := fmt.Sprintf("%s — Valeur : %.2f%s", host.Name, value, alertMetricUnit(rule.Metric))
	if models.IsUPSMetric(rule.Metric) || len(subjects) > 0 {
		pushBody = msg // says more than the value
	}

	return notifychannels.Event{
		LogID:       fmt.Sprintf("rule:%d", rule.ID),
		Channels:    rule.Actions.Channels,
		SMTPSubject: "[ServerSupervisor] Alerte déclenchée",
		SMTPBody:    smtpBody,
		SMTPTo:      smtpTo,
		NtfyTitle:   "ServerSupervisor Alert",
		NtfyBody:    msg,
		NtfyURL:     ntfyURL,
		NtfyClick:   clickURL(cfg, incID),
		Chat:        &notify.ChatMessage{Title: "ServerSupervisor Alert", Text: msg, Color: chatSeverityColor(DetermineSeverity(rule, host, value))},
		LegacyWebhook: map[string]interface{}{
			"title":          "ServerSupervisor Alert",
			"message":        msg,
			"rule_id":        rule.ID,
			"host_id":        host.ID,
			"host_name":      host.Name,
			"metric":         rule.Metric,
			"operator":       rule.Operator,
			"threshold_warn": rule.ThresholdWarn,
			"threshold_crit": rule.ThresholdCrit,
			"value":          value,
			"triggered_at":   time.Now().UTC(),
		},
		Push: &push.Payload{
			Title:  "Alerte : " + rule.DisplayName(),
			Body:   pushBody,
			Tag:    fmt.Sprintf("alert-%d-%s", rule.ID, host.ID),
			URL:    activeIncidentPath(incID),
			Status: "fired",
		},
	}
}

// activeIncidentPath opens the active view on the incident a notification is about.
func activeIncidentPath(incID int64) string {
	return fmt.Sprintf("/alerts?tab=warroom&incident=%d", incID)
}

// clickURL is the incident as a phone outside the application opens it: none
// without a configured base address.
func clickURL(cfg *config.Config, incID int64) string {
	if cfg.BaseURL == "" {
		return ""
	}
	return strings.TrimRight(cfg.BaseURL, "/") + activeIncidentPath(incID)
}

// alertEmailData formats a fired incident into the plain-string fields
// alert_email_template.html expects. Threshold prefers the crit value when
// set, same precedence as AlertRule.DisplayName().
func alertEmailData(cfg *config.Config, rule models.AlertRule, host models.Host, value float64, incID int64) notify.AlertEmailData {
	threshold := rule.ThresholdWarn
	if rule.ThresholdCrit != nil {
		threshold = rule.ThresholdCrit
	}
	thresholdStr := ""
	if threshold != nil {
		thresholdStr = fmt.Sprintf("%.2f", *threshold)
	}

	cooldownMsg := ""
	if rule.Actions.Cooldown > 0 {
		cooldownMsg = formatDuration(rule.Actions.Cooldown)
	}

	data := notify.AlertEmailData{
		RuleName:        rule.DisplayName(),
		RuleID:          rule.ID,
		HostName:        host.Name,
		Metric:          rule.Metric,
		Operator:        rule.Operator,
		Severity:        string(DetermineSeverity(rule, host, value)),
		Threshold:       thresholdStr,
		Value:           fmt.Sprintf("%.2f", value),
		Unit:            alertMetricUnit(rule.Metric),
		TriggeredAt:     time.Now().Local().Format("2006-01-02 15:04:05"),
		IncidentLink:    strings.TrimRight(cfg.BaseURL, "/") + activeIncidentPath(incID),
		CooldownMessage: cooldownMsg,
	}
	if models.IsUPSMetric(rule.Metric) {
		// A condition that holds: "1.00 >= 1.00" would say nothing.
		data.Metric, data.Value = upsConditionLabel(rule.Metric), "Actif"
		data.Operator, data.Threshold = "", "Dès que la condition est vraie"
		if rule.DurationSeconds > 0 {
			data.Threshold = "Condition vraie depuis " + formatDuration(rule.DurationSeconds)
		}
	}
	return data
}

// formatDuration renders a number of seconds as a short human string. Used
// both for AlertActions.Cooldown (the email footer's "no further
// notifications for X") and for how long a resolved incident stayed open
// (resolvedEvent below), hence the days branch cooldowns never hit in
// practice but multi-day incidents can.
func formatDuration(seconds int) string {
	d := time.Duration(seconds) * time.Second
	switch {
	case d >= 24*time.Hour:
		days := int(d.Hours()) / 24
		hours := int(d.Hours()) % 24
		if hours == 0 {
			return fmt.Sprintf("%dj", days)
		}
		return fmt.Sprintf("%dj%dh", days, hours)
	case d >= time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d >= time.Minute:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	default:
		return fmt.Sprintf("%ds", seconds)
	}
}

// ntfyTopicURL resolves the ntfy target for an alert rule. A rule only ever
// overrides the topic (rule.Actions.NtfyTopic); the server (scheme+host) still
// comes from the admin's configured ntfy URL (cfg.NotifyURL) — which may be a
// self-hosted instance, not just ntfy.sh. Falls back to the public ntfy.sh
// service when no server is configured at all, matching prior zero-config
// behavior for anyone who never set the "ntfy_url" setting.
func ntfyTopicURL(base, topic string) string {
	if topic == "" {
		return base
	}
	if base == "" {
		return "https://ntfy.sh/" + topic
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "https://ntfy.sh/" + topic
	}
	u.Path = "/" + topic
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

// resolvedEvent builds the notifychannels.Event for an incident (inc) that
// just resolved on rule/host. Resolution only ever goes out over "browser" —
// smtp/ntfy/legacy webhook don't fire on resolve, matching the pre-existing
// (fired-only) behavior of those channels. The Web Push payload reuses the
// exact tag the fired notification used, so the service worker updates it in
// place instead of leaving the Android/PWA notification stuck in the
// alerting state. The body carries the incident's last known value (same
// field the incidents history table shows) and how long it was open, so a
// resolved push isn't just "back to normal" with no context — every caller
// already has the resolved AlertIncident row in hand, so this needs no extra
// query.
func resolvedEvent(rule models.AlertRule, host models.Host, inc models.AlertIncident) notifychannels.Event {
	duration := formatDuration(int(time.Since(inc.TriggeredAt).Seconds()))
	return notifychannels.Event{
		LogID:    fmt.Sprintf("rule:%d", rule.ID),
		Channels: []string{"browser"},
		Push: &push.Payload{
			Title:  "Résolu : " + rule.DisplayName(),
			Body:   fmt.Sprintf("%s — revenu à la normale (%.2f%s, durée %s)", host.Name, inc.Value, alertMetricUnit(rule.Metric), duration),
			Tag:    fmt.Sprintf("alert-%d-%s", rule.ID, host.ID),
			URL:    "/alerts?tab=incidents",
			Status: "resolved",
		},
	}
}

// newAlertBroadcast returns the OnBrowser callback for a freshly-fired
// incident: a WebSocket "new_alert" event carrying enough detail for the
// frontend's notification bell/list, independent of the Web Push payload
// above (which is sized for a system notification instead).
func newAlertBroadcast(pusher NotificationPusher, rule models.AlertRule, host models.Host, value float64, incID int64) func() {
	return func() {
		if pusher == nil {
			return
		}
		pusher.Broadcast(models.WSNewAlertMessage{
			Type: "new_alert",
			Notification: models.WSAlertIncidentNotification{
				ID:            fmt.Sprintf("alert:%d", incID),
				Type:          "alert_incident",
				RuleID:        rule.ID,
				HostID:        host.ID,
				HostName:      host.Name,
				RuleName:      rule.DisplayName(),
				Metric:        rule.Metric,
				Value:         value,
				TriggeredAt:   time.Now().UTC(),
				ResolvedAt:    nil,
				BrowserNotify: true,
			},
		})
	}
}

// broadcastIncidentUpdate pushes a lightweight WS event so the frontend can refresh its incidents list
// without a polling interval. Fired for both new incidents and resolutions, regardless of channels.
func broadcastIncidentUpdate(pusher NotificationPusher, event string, rule models.AlertRule, hostID string) {
	if pusher == nil {
		return
	}
	pusher.Broadcast(models.WSAlertIncidentUpdate{
		Type:   "alert_incident_update",
		Event:  event, // "fired" | "resolved"
		RuleID: rule.ID,
		HostID: hostID,
	})
}

// triggerAlertCommand creates a remote command on the host when an alert fires,
// if the rule's actions include a CommandTrigger. Returns the dispatched
// command's ID so the caller can link it back to the incident (nil if no
// command was dispatched, whether by design — no CommandTrigger configured —
// or because the target host couldn't be resolved / the dispatch failed).
//
// For Proxmox-scoped alerts the engine builds a synthetic host (ID prefixed by
// "proxmox:") that does not exist in the hosts table. We resolve the target to
// the agent host linked to the Proxmox guest (when scope_mode=guest and a
// confirmed link exists); other Proxmox scopes have no unique linked host, so
// the trigger is skipped.
func triggerAlertCommand(ctx context.Context, dispatcher *dispatch.Dispatcher, db *database.DB, rule models.AlertRule, host models.Host) *string {
	if dispatcher == nil {
		return nil
	}
	ct := rule.Actions.CommandTrigger
	if ct == nil || ct.Module == "" || ct.Action == "" {
		return nil
	}

	targetHostID := host.ID
	targetLabel := host.Name
	ctTarget := ct.Target

	if strings.HasPrefix(host.ID, "docker:container:") {
		// Resolve the real host and, if no explicit target, use the container name.
		containerUUID := strings.TrimPrefix(host.ID, "docker:container:")
		c, err := db.GetDockerContainerByID(ctx, containerUUID)
		if err != nil || c == nil {
			slog.WarnContext(ctx, "alerts: command_trigger skipped — docker container not found", slog.Int64("rule_id", rule.ID), slog.String("container_uuid", containerUUID))
			return nil
		}
		targetHostID = c.HostID
		targetLabel = c.Name
		if ctTarget == "" {
			ctTarget = c.Name
		}
	} else if strings.HasPrefix(host.ID, "docker:compose:") {
		// Compose-level alerts: dispatch to the embedded host, and — if no
		// explicit target — use the project name: a compose_* action needs
		// `docker compose -p <project>`, so leaving ctTarget empty here
		// silently ran it against no project at all.
		hostID, projectName, ok := parseDockerComposeScopeID(host.ID)
		if !ok {
			slog.WarnContext(ctx, "alerts: command_trigger skipped — malformed docker:compose host ID", slog.Int64("rule_id", rule.ID), slog.String("host_id", host.ID))
			return nil
		}
		targetHostID = hostID
		if ctTarget == "" {
			ctTarget = projectName
		}
	}

	if strings.HasPrefix(host.ID, "proxmox:") {
		parts := strings.SplitN(host.ID, ":", 3)
		if len(parts) != 3 || parts[1] != "guest" || parts[2] == "" {
			slog.WarnContext(ctx, "alerts: command_trigger skipped — no linked host for Proxmox scope", slog.Int64("rule_id", rule.ID), slog.String("scope", host.ID))
			return nil
		}
		link, err := db.GetProxmoxGuestLinkByGuest(ctx, parts[2])
		if err != nil || link == nil {
			slog.WarnContext(ctx, "alerts: command_trigger skipped — no host link for Proxmox guest", slog.Int64("rule_id", rule.ID), slog.String("guest", parts[2]))
			return nil
		}
		if link.Status != "confirmed" {
			slog.WarnContext(ctx, "alerts: command_trigger skipped — Proxmox guest link not confirmed", slog.Int64("rule_id", rule.ID), slog.String("guest", parts[2]), slog.String("status", link.Status))
			return nil
		}
		targetHostID = link.HostID
		targetLabel = link.HostName
	}

	payload := ct.Payload
	if payload == "" {
		payload = "{}"
	}
	triggeredBy := fmt.Sprintf("alert:%d", rule.ID)
	auditDetails := fmt.Sprintf(`{"rule_id":%d,"module":%q,"action":%q,"target":%q}`, rule.ID, ct.Module, ct.Action, ctTarget)
	result, err := dispatcher.Create(ctx, dispatch.Request{
		HostID:      targetHostID,
		Module:      ct.Module,
		Action:      ct.Action,
		Target:      ctTarget,
		Payload:     payload,
		TriggeredBy: triggeredBy,
		Audit: &dispatch.AuditLogRequest{
			Username:  "alert-engine",
			Action:    "alert_command_trigger",
			HostID:    targetHostID,
			IPAddress: "",
			Details:   auditDetails,
		},
	})
	if err != nil {
		slog.ErrorContext(ctx, "alerts: failed to create command trigger", slog.Int64("rule_id", rule.ID), slog.String("host_id", targetHostID), slog.Any("err", err))
		return nil
	}
	slog.InfoContext(ctx, "alerts: triggered command", slog.String("module", ct.Module), slog.String("action", ct.Action), slog.String("host", targetLabel), slog.Int64("rule_id", rule.ID))
	if result == nil || result.Command == nil {
		return nil
	}
	return &result.Command.ID
}

// chatSeverityColor is the accent of the Discord embed: the UI's "warning"
// amber for a warn-level breach, the "danger" red otherwise.
func chatSeverityColor(sev AlertSeverity) int {
	if sev == SeverityWarn {
		return 0xf59f00
	}
	return 0xd63939
}
