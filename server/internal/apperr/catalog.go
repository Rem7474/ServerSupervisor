package apperr

import (
	"strings"

	"golang.org/x/text/language"
)

// Error codes — stable identifiers for ErrorCatalog, independent of the
// coarse HTTP-category Code above (e.g. "not_found"). A handler/service
// attaches one via Error.I18n so respondError can render it in the
// caller's language; Message stays the English/dev-facing fallback.
const (
	// Authentication & Authorization
	CodeAdminRequired    = "ADMIN_REQUIRED"
	CodeAuthRequired     = "AUTH_REQUIRED"
	CodeHostAccessDenied = "HOST_ACCESS_DENIED"
	CodeOperatorRequired = "OPERATOR_REQUIRED"
	CodePermissionDenied = "PERMISSION_DENIED"
	CodeInvalidToken     = "INVALID_TOKEN"
	CodeTokenExpired     = "TOKEN_EXPIRED"

	// Validation
	CodeInvalidInput     = "INVALID_INPUT"
	CodeInvalidTimeframe = "INVALID_TIMEFRAME"
	CodeMissingField     = "MISSING_FIELD"
	CodeMissingParameter = "MISSING_PARAMETER"

	// Resource
	CodeNotFound     = "NOT_FOUND"
	CodeNodeNotFound = "NODE_NOT_FOUND"
	CodeConflict     = "CONFLICT"

	// Server
	CodeInternalError    = "INTERNAL_ERROR"
	CodePermissionFailed = "PERMISSION_FAILED"
	CodeProxmoxError     = "PROXMOX_ERROR"

	// Notifications
	CodeInvalidMetric   = "INVALID_METRIC"
	CodeInvalidOperator = "INVALID_OPERATOR"

	// Git release providers (internal/gitprovider)
	CodeGitProviderUnauthorized = "GIT_PROVIDER_UNAUTHORIZED"
	CodeGitProviderRateLimited  = "GIT_PROVIDER_RATE_LIMITED"
	CodeGitProviderNotFound     = "GIT_PROVIDER_NOT_FOUND"
	CodeGitProviderError        = "GIT_PROVIDER_ERROR"
	CodeInvalidGitBaseURL       = "INVALID_GIT_BASE_URL"

	// Uptime SLA and public status page
	CodeInvalidSLOTarget         = "INVALID_SLO_TARGET"
	CodeStatusPagePublicName     = "STATUS_PAGE_PUBLIC_NAME"
	CodeStatusPageTextTooLong    = "STATUS_PAGE_TEXT_TOO_LONG"
	CodeStatusPageUnknownProbe   = "STATUS_PAGE_UNKNOWN_PROBE"
	CodeStatusPageDuplicateProbe = "STATUS_PAGE_DUPLICATE_PROBE"

	// Alert rules (internal/services/alertrule)
	CodeAlertRuleNotFound                = "ALERT_RULE_NOT_FOUND"
	CodeAlertSourceTypeImmutable         = "ALERT_SOURCE_TYPE_IMMUTABLE"
	CodeAlertIncidentResolveFailed       = "ALERT_INCIDENT_RESOLVE_FAILED"
	CodeAlertDockerScopeRequired         = "ALERT_DOCKER_SCOPE_REQUIRED"
	CodeAlertDockerHostNotFound          = "ALERT_DOCKER_HOST_NOT_FOUND"
	CodeAlertDockerContainerNotFound     = "ALERT_DOCKER_CONTAINER_NOT_FOUND"
	CodeAlertComposeProjectNotFound      = "ALERT_COMPOSE_PROJECT_NOT_FOUND"
	CodeAlertProxmoxScopeRequired        = "ALERT_PROXMOX_SCOPE_REQUIRED"
	CodeAlertProxmoxConnNotFound         = "ALERT_PROXMOX_CONNECTION_NOT_FOUND"
	CodeAlertProxmoxNodeNotFound         = "ALERT_PROXMOX_NODE_NOT_FOUND"
	CodeAlertProxmoxStorageNotFound      = "ALERT_PROXMOX_STORAGE_NOT_FOUND"
	CodeAlertProxmoxGuestNotFound        = "ALERT_PROXMOX_GUEST_NOT_FOUND"
	CodeAlertProxmoxDiskNotFound         = "ALERT_PROXMOX_DISK_NOT_FOUND"
	CodeAlertRollingWindowNotAllowed     = "ALERT_ROLLING_WINDOW_NOT_ALLOWED"
	CodeAlertRollingWindowInvalid        = "ALERT_ROLLING_WINDOW_INVALID"
	CodeAlertCooldownNegative            = "ALERT_COOLDOWN_NEGATIVE"
	CodeAlertEscalationNegative          = "ALERT_ESCALATION_NEGATIVE"
	CodeAlertCommandTriggerIncomplete    = "ALERT_COMMAND_TRIGGER_INCOMPLETE"
	CodeAlertMetricUnsupportedForLogs    = "ALERT_METRIC_UNSUPPORTED_FOR_LOGS"
	CodeAlertMetricRequiresProxmox       = "ALERT_METRIC_REQUIRES_PROXMOX"
	CodeAlertTemplateMetricNotHostScoped = "ALERT_TEMPLATE_METRIC_NOT_HOST_SCOPED"
	CodeAlertTemplateNotFound            = "ALERT_TEMPLATE_NOT_FOUND"
	CodeAlertHostGroupNotFound           = "ALERT_HOST_GROUP_NOT_FOUND"
	CodeAlertTargetHostRequired          = "ALERT_TARGET_HOST_REQUIRED"
	CodeAlertTargetGroupRequired         = "ALERT_TARGET_GROUP_REQUIRED"
	CodeAlertTargetTagsRequired          = "ALERT_TARGET_TAGS_REQUIRED"
	CodeAlertTargetTypeInvalid           = "ALERT_TARGET_TYPE_INVALID"
	CodeAlertSyntheticMetricRequired     = "ALERT_SYNTHETIC_METRIC_REQUIRED"
	CodeAlertUPSMetricRequired           = "ALERT_UPS_METRIC_REQUIRED"
	CodeAlertUPSSourceRequired           = "ALERT_UPS_SOURCE_REQUIRED"
	CodeAlertUPSThresholdInvalid         = "ALERT_UPS_THRESHOLD_INVALID"
	CodeAlertUPSNoCommand                = "ALERT_UPS_NO_COMMAND"
	CodeAlertUPSNotFound                 = "ALERT_UPS_NOT_FOUND"

	// Host groups (internal/services/hostgroup)
	CodeHostGroupNotFound         = "HOST_GROUP_NOT_FOUND"
	CodeHostGroupNameRequired     = "HOST_GROUP_NAME_REQUIRED"
	CodeHostGroupFieldTooLong     = "HOST_GROUP_FIELD_TOO_LONG"
	CodeHostGroupNameTaken        = "HOST_GROUP_NAME_TAKEN"
	CodeHostGroupMatchModeInvalid = "HOST_GROUP_MATCH_MODE_INVALID"
	CodeHostGroupCriteriaRequired = "HOST_GROUP_CRITERIA_REQUIRED"
	CodeHostGroupInUse            = "HOST_GROUP_IN_USE"

	// Runbooks (internal/services/runbook)
	CodeRunbookNotFound            = "RUNBOOK_NOT_FOUND"
	CodeRunbookNameRequired        = "RUNBOOK_NAME_REQUIRED"
	CodeRunbookCreateFailed        = "RUNBOOK_CREATE_FAILED"
	CodeRunbookUpdateFailed        = "RUNBOOK_UPDATE_FAILED"
	CodeRunbookNoSteps             = "RUNBOOK_NO_STEPS"
	CodeRunbookRunFailed           = "RUNBOOK_RUN_FAILED"
	CodeRunbookExecutionNotFound   = "RUNBOOK_EXECUTION_NOT_FOUND"
	CodeRunbookStepsRequired       = "RUNBOOK_STEPS_REQUIRED"
	CodeRunbookStepsInvalid        = "RUNBOOK_STEPS_INVALID"
	CodeAlertRuleIDInvalid         = "ALERT_RULE_ID_INVALID"
	CodeAlertChannelInvalid        = "ALERT_CHANNEL_INVALID"
	CodeAlertCommandModuleInvalid  = "ALERT_COMMAND_MODULE_INVALID"
	CodeAlertCommandActionInvalid  = "ALERT_COMMAND_ACTION_INVALID"
	CodeAlertCommandTargetRequired = "ALERT_COMMAND_TARGET_REQUIRED"
	CodeRunbookStepHostRequired    = "RUNBOOK_STEP_HOST_REQUIRED"
	CodeRunbookStepHostNotFound    = "RUNBOOK_STEP_HOST_NOT_FOUND"
	CodeRunbookStepModuleInvalid   = "RUNBOOK_STEP_MODULE_INVALID"
	CodeRunbookStepActionInvalid   = "RUNBOOK_STEP_ACTION_INVALID"
	CodeRunbookStepTargetRequired  = "RUNBOOK_STEP_TARGET_REQUIRED"

	// Config / scheduled tasks / Proxmox / release trackers / discovery / host permissions
	CodeHostPermLevelInvalid          = "HOST_PERM_LEVEL_INVALID"
	CodeConfigParamUnknown            = "CONFIG_PARAM_UNKNOWN"
	CodeConfigParamEnvOnly            = "CONFIG_PARAM_ENV_ONLY"
	CodeConfigParamNotEditable        = "CONFIG_PARAM_NOT_EDITABLE"
	CodeConfigValueInvalid            = "CONFIG_VALUE_INVALID"
	CodeConfigSaveFailed              = "CONFIG_SAVE_FAILED"
	CodeConfigResetFailed             = "CONFIG_RESET_FAILED"
	CodeScheduledTaskModuleInvalid    = "SCHEDULED_TASK_MODULE_INVALID"
	CodeScheduledTaskActionRequired   = "SCHEDULED_TASK_ACTION_REQUIRED"
	CodeScheduledTaskCronInvalid      = "SCHEDULED_TASK_CRON_INVALID"
	CodeCommandPayloadInvalid         = "COMMAND_PAYLOAD_INVALID"
	CodeCommandEnvNameInvalid         = "COMMAND_ENV_NAME_INVALID"
	CodeProxmoxLinkStatusInvalid      = "PROXMOX_LINK_STATUS_INVALID"
	CodeProxmoxMetricsSourceInvalid   = "PROXMOX_METRICS_SOURCE_INVALID"
	CodeProxmoxConsoleQemuUnsupported = "PROXMOX_CONSOLE_QEMU_UNSUPPORTED"
	CodeProxmoxConsoleNotConfigured   = "PROXMOX_CONSOLE_NOT_CONFIGURED"
	CodeProxmoxVNCQemuOnly            = "PROXMOX_VNC_QEMU_ONLY"
	CodeProxmoxConsoleAdminOnly       = "PROXMOX_CONSOLE_ADMIN_ONLY"
	CodeProxmoxGuestNotFound          = "PROXMOX_GUEST_NOT_FOUND"
	CodeTrackerComposeTargetRequired  = "TRACKER_COMPOSE_TARGET_REQUIRED"
	CodeTrackerNoInitialCheck         = "TRACKER_NO_INITIAL_CHECK"
	CodeAptRepositoryChanged          = "APT_REPOSITORY_CHANGED"
	CodeTrackerWatchOnly              = "TRACKER_WATCH_ONLY"
	CodeTrackerNoInitialRelease       = "TRACKER_NO_INITIAL_RELEASE"
	CodeDiscoveryCIDRInvalid          = "DISCOVERY_CIDR_INVALID"
	CodeDiscoveryIPv4Only             = "DISCOVERY_IPV4_ONLY"
	CodeDiscoveryPrefixRange          = "DISCOVERY_PREFIX_RANGE"
	CodeDiscoveryPrivateOnly          = "DISCOVERY_PRIVATE_ONLY"
	CodeDiscoverySubnetNotAllowed     = "DISCOVERY_SUBNET_NOT_ALLOWED"
	CodeDiscoveryIPInvalid            = "DISCOVERY_IP_INVALID"
	CodeDiscoveryPortsInvalid         = "DISCOVERY_PORTS_INVALID"
	CodeDiscoveryTooManyPorts         = "DISCOVERY_TOO_MANY_PORTS"
	CodeDiscoveryAgentUnsupported     = "DISCOVERY_AGENT_UNSUPPORTED"
	CodeDiscoveryScanDisabled         = "DISCOVERY_SCAN_DISABLED"
	CodeDiscoverySNMPInvalid          = "DISCOVERY_SNMP_INVALID"
	CodeDiscoveryJobActive            = "DISCOVERY_JOB_ACTIVE"

	// Network map
	CodeTopologyChanged              = "TOPOLOGY_CHANGED"
	CodeSettingsWebhookURLInvalid    = "SETTINGS_WEBHOOK_URL_INVALID"
	CodeSettingsWebhookNotConfigured = "SETTINGS_WEBHOOK_NOT_CONFIGURED"
	CodeSettingsWebhookSendFailed    = "SETTINGS_WEBHOOK_SEND_FAILED"

	// Security watch (internal/services/vulnwatch) and its MCP rights
	CodeOAuthWriteNeedsRead      = "OAUTH_WRITE_NEEDS_READ"
	CodeVulnWatchContextConflict = "VULNWATCH_CONTEXT_CONFLICT"
	CodeVulnWatchContextInvalid  = "VULNWATCH_CONTEXT_INVALID"
	CodeVulnWatchItemNotFound    = "VULNWATCH_ITEM_NOT_FOUND"
	CodeVulnWatchItemClosed      = "VULNWATCH_ITEM_CLOSED"
	CodeVulnWatchPriorityChanged = "VULNWATCH_PRIORITY_CHANGED"
	CodeVulnWatchDecisionInvalid = "VULNWATCH_DECISION_INVALID"
	CodeVulnWatchCommentInvalid  = "VULNWATCH_COMMENT_INVALID"

	// Pull requests (services/pullrequests)
	CodeGitAccountNotFound      = "GIT_ACCOUNT_NOT_FOUND"
	CodeGitRepositoryNotFound   = "GIT_REPOSITORY_NOT_FOUND"
	CodeGitPullNotFound         = "GIT_PULL_NOT_FOUND"
	CodeGitPublicURL            = "GIT_PUBLIC_URL_MISSING"
	CodeGitStateInvalid         = "GIT_STATE_INVALID"
	CodeGitInstallationUnknown  = "GIT_INSTALLATION_UNKNOWN"
	CodeGitURLInvalid           = "GIT_URL_INVALID"
	CodeGitRepositoryUnreadable = "GIT_REPOSITORY_UNREADABLE"
	CodeGitRepositoryTracked    = "GIT_REPOSITORY_TRACKED"
	CodeGitAccessAmbiguous      = "GIT_ACCESS_AMBIGUOUS"
	CodeGitTokenInvalid         = "GIT_TOKEN_INVALID"
	CodeGitNotInstalled         = "GIT_NOT_INSTALLED"
	CodeGitRefused              = "GIT_REFUSED"
	CodeGitRateLimited          = "GIT_RATE_LIMITED"
	CodeGitUnreachable          = "GIT_UNREACHABLE"
	CodeGitDemo                 = "GIT_DEMO"

	// API keys (internal/services/apikey, api.APIKeyOrSessionMiddleware)
	CodeAPIKeyInvalid        = "API_KEY_INVALID"
	CodeAPIKeyExpired        = "API_KEY_EXPIRED"
	CodeAPIKeyRevoked        = "API_KEY_REVOKED"
	CodeAPIKeyReadOnly       = "API_KEY_READ_ONLY"
	CodeAPIKeyRouteForbidden = "API_KEY_ROUTE_FORBIDDEN"
	CodeAPIKeyRateLimited    = "API_KEY_RATE_LIMITED"
	CodeAPIKeyNameInvalid    = "API_KEY_NAME_INVALID"
	CodeAPIKeyScopeInvalid   = "API_KEY_SCOPE_INVALID"
	CodeAPIKeyExpiryInvalid  = "API_KEY_EXPIRY_INVALID"
	CodeAPIKeyLimitReached   = "API_KEY_LIMIT_REACHED"
	CodeAPIKeyNotFound       = "API_KEY_NOT_FOUND"

	// Network exposure (internal/services/exposure)
	CodeExposureFindingNotFound  = "EXPOSURE_FINDING_NOT_FOUND"
	CodeExposureAckReasonMissing = "EXPOSURE_ACK_REASON_MISSING"
	CodeInventoryTargetNotFound  = "INVENTORY_TARGET_NOT_FOUND"
	CodeInventoryEnrollBlocked   = "INVENTORY_ENROLL_BLOCKED"
	CodeInventoryNameInvalid     = "INVENTORY_NAME_INVALID"
	CodeInventoryCursorInvalid   = "INVENTORY_CURSOR_INVALID"
	CodeInventoryKindInvalid     = "INVENTORY_KIND_INVALID"
	CodeInventoryMatchInvalid    = "INVENTORY_MATCH_INVALID"
	CodeInventorySearchTooShort  = "INVENTORY_SEARCH_TOO_SHORT"
	CodeInventorySinceInvalid    = "INVENTORY_SINCE_INVALID"

	// MCP access (internal/services/oauth) and the second factor it asks
	CodeSecondFactorInvalid   = "SECOND_FACTOR_INVALID"
	CodeSecondFactorBlocked   = "SECOND_FACTOR_BLOCKED"
	CodeOAuthRequestGone      = "OAUTH_REQUEST_GONE"
	CodeProxmoxConnectionGone = "PROXMOX_CONNECTION_UNAVAILABLE"
	CodeOAuthNotAllowed       = "OAUTH_NOT_ALLOWED"
	CodeOAuthMFARequired      = "OAUTH_MFA_REQUIRED"
	CodeOAuthNoScope          = "OAUTH_NO_SCOPE"
	CodeOAuthGrantNotFound    = "OAUTH_GRANT_NOT_FOUND"
	CodeOAuthRightsChanged    = "OAUTH_RIGHTS_CHANGED"
	CodeOAuthAddByHolder      = "OAUTH_ADD_BY_HOLDER"
	CodeOAuthScopeNotAllowed  = "OAUTH_SCOPE_NOT_ALLOWED"
	CodeOAuthKeepOneRight     = "OAUTH_KEEP_ONE_RIGHT"
	CodeUserNotFound          = "USER_NOT_FOUND"

	CodeLogsUnavailable      = "LOGS_UNAVAILABLE"
	CodeLogDetectionNotFound = "LOG_DETECTION_NOT_FOUND"
	CodeLogDetectionKeyTaken = "LOG_DETECTION_KEY_TAKEN"
	CodeLogDetectionInvalid  = "LOG_DETECTION_INVALID"
	CodeLogDetectionBuiltin  = "LOG_DETECTION_BUILTIN"

	// UPS supervised through NUT (internal/services/ups)
	CodeUPSConnectionNotFound  = "UPS_CONNECTION_NOT_FOUND"
	CodeUPSConnectionExists    = "UPS_CONNECTION_EXISTS"
	CodeUPSNotFound            = "UPS_NOT_FOUND"
	CodeUPSNameInvalid         = "UPS_NAME_INVALID"
	CodeUPSAddressInvalid      = "UPS_ADDRESS_INVALID"
	CodeUPSIntervalInvalid     = "UPS_INTERVAL_INVALID"
	CodeUPSCredentialsInvalid  = "UPS_CREDENTIALS_INVALID"
	CodeUPSUsernameRequired    = "UPS_USERNAME_REQUIRED"
	CodeUPSPasswordRequired    = "UPS_PASSWORD_REQUIRED"
	CodeUPSUnknownHost         = "UPS_UNKNOWN_HOST"
	CodeUPSStillDeclared       = "UPS_STILL_DECLARED"
	CodeUPSConnectionDisabled  = "UPS_CONNECTION_DISABLED"
	CodeUPSOutcomeUnknown      = "UPS_OUTCOME_UNKNOWN"
	CodeUPSNoCredentials       = "UPS_NO_CREDENTIALS"
	CodeUPSAccessDenied        = "UPS_ACCESS_DENIED"
	CodeUPSRejected            = "UPS_REJECTED"
	CodeUPSUnreachable         = "UPS_UNREACHABLE"
	CodeUPSCommandBlocked      = "UPS_COMMAND_BLOCKED"
	CodeUPSCommandUnsupported  = "UPS_COMMAND_UNSUPPORTED"
	CodeUPSTestNotNow          = "UPS_TEST_NOT_NOW"
	CodeUPSRiskNotAcknowledged = "UPS_RISK_NOT_ACKNOWLEDGED"
	CodeUPSVariableBlocked     = "UPS_VARIABLE_BLOCKED"
	CodeUPSVariableUnsupported = "UPS_VARIABLE_UNSUPPORTED"
	CodeUPSValueInvalid        = "UPS_VALUE_INVALID"
)

// DefaultLanguage is what GetMessage falls back to for a language it has no
// text for. It is also the language the literal apperr.Error.Message is
// written in, so the two agree in logs.
const DefaultLanguage = "en"

// SupportedLanguages are the languages every catalog entry must provide.
// Adding one means adding its code here and its text to each entry —
// catalog_test.go fails on any entry that misses it.
var SupportedLanguages = []string{"en", "fr"}

// ErrorMessage holds one catalog entry's text per language code. {name}
// placeholders are substituted from the Params passed to GetMessage.
//
// A map rather than a struct with one field per language: a third language is
// then purely additive at each entry instead of a struct change that touches
// every one of them.
type ErrorMessage map[string]string

// ErrorCatalog maps stable i18n keys to translated messages.
var ErrorCatalog = map[string]ErrorMessage{
	CodeAdminRequired: {
		"en": "admin access required",
		"fr": "accès administrateur requis",
	},
	CodeAuthRequired: {
		"en": "authentication required",
		"fr": "authentification requise",
	},
	CodeHostAccessDenied: {
		"en": "access denied to this host",
		"fr": "accès refusé à cet hôte",
	},
	CodeOperatorRequired: {
		"en": "operator rights required on this host",
		"fr": "droits opérateur requis sur cet hôte",
	},
	CodePermissionDenied: {
		"en": "permission denied",
		"fr": "accès refusé",
	},
	CodeInvalidToken: {
		"en": "invalid token",
		"fr": "jeton invalide",
	},
	CodeTokenExpired: {
		"en": "token expired",
		"fr": "jeton expiré",
	},
	CodeInvalidInput: {
		"en": "invalid input",
		"fr": "entrée invalide",
	},
	CodeInvalidTimeframe: {
		"en": "invalid timeframe; allowed: hour day week month year",
		"fr": "période invalide ; autorisées : hour day week month year",
	},
	CodeMissingField: {
		"en": "missing required field",
		"fr": "champ obligatoire manquant",
	},
	CodeMissingParameter: {
		"en": "missing required parameter",
		"fr": "paramètre obligatoire manquant",
	},
	CodeNotFound: {
		"en": "not found",
		"fr": "non trouvé",
	},
	CodeNodeNotFound: {
		"en": "node not found",
		"fr": "nœud non trouvé",
	},
	CodeConflict: {
		"en": "conflict",
		"fr": "conflit",
	},
	CodeInternalError: {
		"en": "internal server error",
		"fr": "erreur interne du serveur",
	},
	CodePermissionFailed: {
		"en": "permission check failed",
		"fr": "vérification des permissions échouée",
	},
	CodeProxmoxError: {
		"en": "proxmox operation failed",
		"fr": "opération Proxmox échouée",
	},
	CodeInvalidMetric: {
		"en": "invalid metric",
		"fr": "métrique invalide",
	},
	CodeInvalidOperator: {
		"en": "invalid operator",
		"fr": "opérateur invalide",
	},
	CodeGitProviderUnauthorized: {
		"en": "invalid or expired {provider} token (401) — check the access token (GITHUB_TOKEN in settings for GitHub)",
		"fr": "token {provider} invalide ou expiré (401) — vérifiez le token d'accès (GITHUB_TOKEN dans les paramètres pour GitHub)",
	},
	CodeGitProviderRateLimited: {
		"en": "{provider} rate limit reached or access denied (403) — check the access token and its permissions",
		"fr": "limite de taux {provider} atteinte ou accès refusé (403) — vérifiez le token d'accès et ses permissions",
	},
	CodeGitProviderNotFound: {
		"en": "repository not found on {provider} (404) — check owner/repo and the instance URL",
		"fr": "dépôt introuvable sur {provider} (404) — vérifiez owner/repo et l'URL de l'instance",
	},
	CodeGitProviderError: {
		"en": "{provider} API error ({status})",
		"fr": "erreur {provider} API ({status})",
	},
	CodeInvalidGitBaseURL: {
		"en": "invalid instance URL: it must be an http(s) URL with a host, without credentials, query string, loopback or link-local address",
		"fr": "URL d'instance invalide : elle doit être une URL http(s) avec un hôte, sans identifiants, paramètres, adresse loopback ni lien-local",
	},

	CodeInvalidSLOTarget: {
		"en": "the availability objective must be greater than 0 and at most 100 %",
		"fr": "l'objectif de disponibilité doit être supérieur à 0 et au plus égal à 100 %",
	},
	CodeStatusPagePublicName: {
		"en": "each published service needs a public name of 1 to 80 characters",
		"fr": "chaque service publié doit avoir un nom public de 1 à 80 caractères",
	},
	CodeStatusPageTextTooLong: {
		"en": "the status page title is limited to 120 characters and its description to 500",
		"fr": "le titre de la page de statut est limité à 120 caractères et sa description à 500",
	},
	CodeStatusPageUnknownProbe: {
		"en": "a published service refers to a probe that does not exist",
		"fr": "un service publié fait référence à une sonde inexistante",
	},
	CodeStatusPageDuplicateProbe: {
		"en": "a probe can only be published once",
		"fr": "une sonde ne peut être publiée qu'une seule fois",
	},

	CodeAlertRuleNotFound:             {"en": "alert rule not found", "fr": "règle d'alerte introuvable"},
	CodeAlertSourceTypeImmutable:      {"en": "changing source_type is not allowed", "fr": "le changement de source_type n'est pas autorisé"},
	CodeAlertIncidentResolveFailed:    {"en": "rule updated, but resolving its open incidents failed", "fr": "règle mise à jour, mais échec de résolution des incidents ouverts"},
	CodeAlertDockerScopeRequired:      {"en": "a Docker scope is required", "fr": "le scope Docker est requis"},
	CodeAlertDockerHostNotFound:       {"en": "host not found for this Docker scope", "fr": "hôte introuvable pour ce scope Docker"},
	CodeAlertDockerContainerNotFound:  {"en": "Docker container not found for this scope", "fr": "conteneur Docker introuvable pour ce scope"},
	CodeAlertComposeProjectNotFound:   {"en": "Compose project not found for this scope", "fr": "projet Compose introuvable pour ce scope"},
	CodeAlertProxmoxScopeRequired:     {"en": "a Proxmox scope is required", "fr": "le scope Proxmox est requis"},
	CodeAlertProxmoxConnNotFound:      {"en": "Proxmox connection not found for this scope", "fr": "connexion Proxmox introuvable pour ce scope"},
	CodeAlertProxmoxNodeNotFound:      {"en": "Proxmox node not found for this scope", "fr": "nœud Proxmox introuvable pour ce scope"},
	CodeAlertProxmoxStorageNotFound:   {"en": "Proxmox storage not found for this scope", "fr": "stockage Proxmox introuvable pour ce scope"},
	CodeAlertProxmoxGuestNotFound:     {"en": "Proxmox VM/LXC not found for this scope", "fr": "VM/LXC Proxmox introuvable pour ce scope"},
	CodeAlertProxmoxDiskNotFound:      {"en": "Proxmox physical disk not found for this scope", "fr": "disque physique Proxmox introuvable pour ce scope"},
	CodeAlertRollingWindowNotAllowed:  {"en": "the rolling-average window does not apply to this metric", "fr": "la fenêtre de moyenne glissante n'est pas applicable à cette métrique"},
	CodeAlertRollingWindowInvalid:     {"en": "invalid rolling-average window (allowed: 1h, 6h, 24h)", "fr": "fenêtre de moyenne glissante invalide (valeurs autorisées : 1h, 6h, 24h)"},
	CodeAlertCooldownNegative:         {"en": "the silence period must be zero or positive", "fr": "la période de silence doit être positive ou nulle"},
	CodeAlertEscalationNegative:       {"en": "the escalation delay must be zero or positive", "fr": "le délai d'escalade doit être positif ou nul"},
	CodeAlertCommandTriggerIncomplete: {"en": "a command trigger must define both a module and an action", "fr": "le déclencheur de commande doit définir un module et une action"},
	CodeAlertMetricUnsupportedForLogs: {"en": "metric not supported for logs", "fr": "métrique non supportée pour les logs"},
	CodeAlertMetricRequiresProxmox:    {"en": "this metric requires a Proxmox source", "fr": "la métrique requiert une source Proxmox"},
	CodeAlertTemplateMetricNotHostScoped: {
		"en": "Docker, Proxmox, synthetic and UPS metrics cannot be used in a template — they do not apply host by host",
		"fr": "les métriques Docker, Proxmox, synthétiques ou d'onduleur ne peuvent pas être utilisées dans un template — elles ne s'appliquent pas hôte par hôte",
	},
	CodeAlertTemplateNotFound:    {"en": "template not found", "fr": "modèle introuvable"},
	CodeAlertHostGroupNotFound:   {"en": "host group not found for this rule", "fr": "groupe d'hôtes introuvable pour cette règle"},
	CodeAlertTargetHostRequired:  {"en": "an agent rule targeting a host must name the host", "fr": "une règle agent ciblant un hôte doit préciser l'hôte"},
	CodeAlertTargetGroupRequired: {"en": "a rule targeting a group must name the group", "fr": "une règle ciblant un groupe doit préciser le groupe"},
	CodeAlertTargetTagsRequired:  {"en": "a rule targeting tags must name at least one tag", "fr": "une règle ciblant des tags doit préciser au moins un tag"},
	CodeAlertTargetTypeInvalid:   {"en": "invalid target type {type} (allowed: host, all, group, tag)", "fr": "type de cible {type} invalide (valeurs autorisées : host, all, group, tag)"},
	CodeAlertSyntheticMetricRequired: {
		"en": "the metric {metric} is not a synthetic monitoring metric",
		"fr": "la métrique {metric} n'est pas une métrique de supervision synthétique",
	},
	CodeAlertUPSMetricRequired:    {"en": "the metric {metric} is not a UPS metric", "fr": "la métrique {metric} n'est pas une métrique d'onduleur"},
	CodeAlertUPSSourceRequired:    {"en": "the metric {metric} needs the UPS source", "fr": "la métrique {metric} est réservée à la source Onduleurs"},
	CodeAlertUPSThresholdInvalid:  {"en": "a UPS rule uses the operator >= with a threshold of 1 (fires) or 2 (never fires)", "fr": "une règle d'onduleur utilise l'opérateur >= avec un seuil de 1 (se déclenche) ou 2 (jamais)"},
	CodeAlertUPSNoCommand:         {"en": "a UPS rule cannot run a command: a UPS is not a host", "fr": "une règle d'onduleur ne peut pas lancer de commande : un onduleur n'est pas un hôte"},
	CodeAlertUPSNotFound:          {"en": "UPS not found for this rule", "fr": "onduleur introuvable pour cette règle"},
	CodeHostGroupNotFound:         {"en": "host group not found", "fr": "groupe d'hôtes introuvable"},
	CodeHostGroupNameRequired:     {"en": "the group name is required", "fr": "le nom du groupe est requis"},
	CodeHostGroupFieldTooLong:     {"en": "the group name and OS filter must not exceed 100 characters", "fr": "le nom du groupe et le filtre d'OS ne doivent pas dépasser 100 caractères"},
	CodeHostGroupNameTaken:        {"en": "a host group with this name already exists", "fr": "un groupe d'hôtes porte déjà ce nom"},
	CodeHostGroupMatchModeInvalid: {"en": "invalid match mode (allowed: all, any)", "fr": "mode de correspondance invalide (valeurs autorisées : all, any)"},
	CodeHostGroupCriteriaRequired: {"en": "a group needs at least one tag or an OS filter", "fr": "un groupe doit définir au moins un tag ou un filtre d'OS"},
	CodeHostGroupInUse:            {"en": "this group is still targeted by alert rules ({count}): retarget them before deleting it", "fr": "ce groupe est encore ciblé par des règles d'alerte ({count}) : changez leur cible avant de le supprimer"},

	CodeRunbookNotFound:               {"en": "runbook not found", "fr": "runbook introuvable"},
	CodeRunbookNameRequired:           {"en": "the runbook name is required", "fr": "le nom du runbook est requis"},
	CodeRunbookCreateFailed:           {"en": "could not create the runbook", "fr": "erreur lors de la création du runbook"},
	CodeRunbookUpdateFailed:           {"en": "could not update the runbook", "fr": "erreur lors de la mise à jour du runbook"},
	CodeRunbookNoSteps:                {"en": "this runbook has no steps", "fr": "ce runbook n'a aucune étape"},
	CodeRunbookRunFailed:              {"en": "could not start the runbook", "fr": "erreur lors du lancement du runbook"},
	CodeRunbookExecutionNotFound:      {"en": "execution not found", "fr": "exécution introuvable"},
	CodeRunbookStepsRequired:          {"en": "a runbook must have at least one step", "fr": "le runbook doit avoir au moins une étape"},
	CodeRunbookStepsInvalid:           {"en": "could not validate the steps", "fr": "erreur lors de la validation des étapes"},
	CodeAlertRuleIDInvalid:            {"en": "invalid alert rule id", "fr": "identifiant de règle invalide"},
	CodeAlertChannelInvalid:           {"en": "invalid notification channel: {channel}", "fr": "canal de notification invalide : {channel}"},
	CodeAlertCommandModuleInvalid:     {"en": "invalid command module: {module}", "fr": "module de commande invalide : {module}"},
	CodeAlertCommandActionInvalid:     {"en": "invalid action for module {module}: {action}", "fr": "action invalide pour le module {module} : {action}"},
	CodeAlertCommandTargetRequired:    {"en": "module {module} requires a target", "fr": "le module {module} requiert une cible"},
	CodeRunbookStepHostRequired:       {"en": "step {step}: the host is required", "fr": "étape {step} : l'hôte est requis"},
	CodeRunbookStepHostNotFound:       {"en": "step {step}: host not found", "fr": "étape {step} : hôte introuvable"},
	CodeRunbookStepModuleInvalid:      {"en": "step {step}: invalid module ({module})", "fr": "étape {step} : module invalide ({module})"},
	CodeRunbookStepActionInvalid:      {"en": "step {step}: invalid action for module {module} ({action})", "fr": "étape {step} : action invalide pour le module {module} ({action})"},
	CodeRunbookStepTargetRequired:     {"en": "step {step}: module {module} requires a target", "fr": "étape {step} : le module {module} requiert une cible"},
	CodeHostPermLevelInvalid:          {"en": "level must be 'viewer' or 'operator'", "fr": "le niveau doit être 'viewer' ou 'operator'"},
	CodeConfigParamUnknown:            {"en": "unknown configuration parameter: {key}", "fr": "paramètre de configuration inconnu : {key}"},
	CodeConfigParamEnvOnly:            {"en": "parameter {key} is managed through the Docker environment only", "fr": "le paramètre {key} est géré uniquement via l'environnement Docker"},
	CodeConfigParamNotEditable:        {"en": "parameter {key} is not editable", "fr": "le paramètre {key} n'est pas modifiable"},
	CodeConfigValueInvalid:            {"en": "invalid value for {key}: {reason}", "fr": "valeur invalide pour {key} : {reason}"},
	CodeConfigSaveFailed:              {"en": "could not save {key}: {reason}", "fr": "erreur lors de l'enregistrement de {key} : {reason}"},
	CodeConfigResetFailed:             {"en": "could not reset {key}: {reason}", "fr": "erreur lors de la réinitialisation de {key} : {reason}"},
	CodeScheduledTaskModuleInvalid:    {"en": "invalid module: {module}", "fr": "module invalide : {module}"},
	CodeScheduledTaskActionRequired:   {"en": "action is required", "fr": "action requise"},
	CodeScheduledTaskCronInvalid:      {"en": "invalid cron expression: {reason}", "fr": "expression cron invalide : {reason}"},
	CodeCommandPayloadInvalid:         {"en": "invalid parameters: a JSON object is expected", "fr": "paramètres invalides : un objet JSON est attendu"},
	CodeCommandEnvNameInvalid:         {"en": "variable names must start with SS_ and use only capitals, digits and underscores", "fr": "les noms de variables doivent commencer par SS_ et n'utiliser que des majuscules, des chiffres et des tirets bas"},
	CodeProxmoxLinkStatusInvalid:      {"en": "invalid status: must be suggested, confirmed or ignored", "fr": "status invalide : doit être suggested, confirmed ou ignored"},
	CodeProxmoxMetricsSourceInvalid:   {"en": "invalid metrics_source: must be auto, agent or proxmox", "fr": "metrics_source invalide : doit être auto, agent ou proxmox"},
	CodeProxmoxConsoleQemuUnsupported: {"en": "the terminal console is for LXC containers: use the VNC console for QEMU VMs", "fr": "la console terminal est réservée aux conteneurs LXC : utilisez la console VNC pour les VM QEMU"},
	CodeProxmoxConsoleNotConfigured:   {"en": "PVE console is not configured for this connection: credentials required", "fr": "console PVE non configurée pour cette connexion : identifiants requis"},
	CodeProxmoxVNCQemuOnly:            {"en": "the VNC console is only available for QEMU VMs", "fr": "la console VNC n'est disponible que pour les VM QEMU"},
	CodeProxmoxConsoleAdminOnly:       {"en": "the Proxmox console is restricted to administrators", "fr": "la console Proxmox est réservée aux administrateurs"},
	CodeProxmoxGuestNotFound:          {"en": "Proxmox guest not found", "fr": "invité Proxmox introuvable"},
	CodeUPSConnectionNotFound:         {"en": "NUT connection not found", "fr": "connexion NUT introuvable"},
	CodeUPSConnectionExists:           {"en": "this upsd server is already configured", "fr": "ce serveur upsd est déjà configuré"},
	CodeUPSNotFound:                   {"en": "UPS not found", "fr": "onduleur introuvable"},
	CodeUPSNameInvalid:                {"en": "the name is required (255 characters at most)", "fr": "le nom est obligatoire (255 caractères au plus)"},
	CodeUPSAddressInvalid:             {"en": "the address must be a host name or an IP, without http://, and the port between 1 and 65535", "fr": "l'adresse doit être un nom d'hôte ou une IP, sans http://, et le port entre 1 et 65535"},
	CodeUPSIntervalInvalid:            {"en": "the poll interval must be between {min} and {max} seconds", "fr": "l'intervalle de lecture doit être compris entre {min} et {max} secondes"},
	CodeUPSCredentialsInvalid:         {"en": "the NUT user or password is too long or contains characters upsd cannot read", "fr": "l'utilisateur ou le mot de passe NUT est trop long ou contient des caractères illisibles pour upsd"},
	CodeUPSUsernameRequired:           {"en": "a password needs a NUT user", "fr": "un mot de passe demande un utilisateur NUT"},
	CodeUPSPasswordRequired:           {"en": "type the NUT password: none is stored for this user and address", "fr": "saisissez le mot de passe NUT : aucun n'est enregistré pour cet utilisateur et cette adresse"},
	CodeUPSUnknownHost:                {"en": "one of the hosts does not exist", "fr": "l'un des hôtes n'existe pas"},
	CodeUPSStillDeclared:              {"en": "upsd still declares this UPS: remove it from ups.conf first", "fr": "upsd déclare encore cet onduleur : retirez-le d'abord de ups.conf"},
	CodeUPSConnectionDisabled:         {"en": "this NUT connection is disabled: enable it first", "fr": "cette connexion NUT est désactivée : réactivez-la d'abord"},
	CodeUPSOutcomeUnknown:             {"en": "upsd did not answer after the request was sent: the UPS may have carried it out. Check its state before trying again.", "fr": "upsd n'a pas répondu après l'envoi : l'onduleur a peut-être exécuté la demande. Vérifiez son état avant de recommencer."},
	CodeUPSNoCredentials:              {"en": "this connection has no NUT user: add one to send commands", "fr": "cette connexion n'a pas d'utilisateur NUT : ajoutez-en un pour envoyer des commandes"},
	CodeUPSAccessDenied:               {"en": "upsd refused: wrong NUT user or password, or missing right in upsd.users", "fr": "upsd a refusé : utilisateur ou mot de passe NUT incorrect, ou droit manquant dans upsd.users"},
	CodeUPSRejected:                   {"en": "upsd refused the request ({reason})", "fr": "upsd a refusé la demande ({reason})"},
	CodeUPSUnreachable:                {"en": "the NUT server cannot be reached: nothing was sent", "fr": "le serveur NUT est injoignable : rien n'a été envoyé"},
	CodeUPSCommandBlocked:             {"en": "ServerSupervisor never sends this command, it could cut the power of running machines", "fr": "ServerSupervisor n'envoie jamais cette commande : elle pourrait couper des machines en service"},
	CodeUPSCommandUnsupported:         {"en": "this UPS does not support this command", "fr": "cet onduleur ne prend pas en charge cette commande"},
	CodeUPSTestNotNow:                 {"en": "a battery test needs mains power and a charged battery: try again later", "fr": "un test de batterie demande le secteur et une batterie chargée : réessayez plus tard"},
	CodeUPSRiskNotAcknowledged:        {"en": "this change can cut the power of the machines: confirm the risk", "fr": "ce changement peut couper les machines alimentées : confirmez le risque"},
	CodeUPSVariableBlocked:            {"en": "ServerSupervisor never changes this variable, it could cut the power of running machines", "fr": "ServerSupervisor ne modifie jamais cette variable : elle pourrait couper des machines en service"},
	CodeUPSVariableUnsupported:        {"en": "this UPS does not let this variable be changed", "fr": "cet onduleur ne permet pas de modifier cette variable"},
	CodeUPSValueInvalid:               {"en": "the UPS does not accept this value", "fr": "l'onduleur n'accepte pas cette valeur"},
	CodeTrackerComposeTargetRequired:  {"en": "compose mode: configure a target VM and a compose project to trigger manually", "fr": "mode compose : configurez une VM cible et un projet compose pour déclencher manuellement"},
	CodeTrackerNoInitialCheck:         {"en": "no initial check has run yet: wait for the next polling cycle before triggering manually", "fr": "aucune vérification initiale effectuée — attendez le prochain cycle de polling avant de déclencher manuellement"},
	CodeAptRepositoryChanged:          {"en": "this repository problem has changed since it was read: check it again", "fr": "ce problème de dépôt a changé depuis sa lecture : vérifiez-le à nouveau"},
	CodeTrackerWatchOnly:              {"en": "tracker is watch-only: configure a target VM and a task to trigger manually", "fr": "tracker en mode surveillance seule — configurez une VM cible et une tâche pour déclencher manuellement"},
	CodeTrackerNoInitialRelease:       {"en": "no initial release recorded: wait for the next polling cycle before triggering manually", "fr": "aucune release initiale enregistrée — attendez le prochain cycle de polling avant de déclencher manuellement"},
	CodeDiscoveryCIDRInvalid:          {"en": "invalid CIDR address", "fr": "adresse CIDR invalide"},
	CodeDiscoveryIPv4Only:             {"en": "only IPv4 is supported for network discovery", "fr": "seul IPv4 est pris en charge pour la découverte réseau"},
	CodeSettingsWebhookURLInvalid:     {"en": "invalid {provider} webhook URL: it must be an https URL that does not target a local or private address", "fr": "URL de webhook {provider} invalide : elle doit être en https et ne pas cibler une adresse locale ou privée"},
	CodeSettingsWebhookNotConfigured:  {"en": "{provider} webhook URL not configured", "fr": "URL de webhook {provider} non configurée"},
	CodeSettingsWebhookSendFailed:     {"en": "could not send the {provider} test message: {reason}", "fr": "échec de l'envoi du message de test {provider} : {reason}"},
	CodeDiscoveryPrivateOnly:          {"en": "only private IPv4 addresses (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16) can be probed", "fr": "seules les adresses IPv4 privées (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16) peuvent être sondées"},
	CodeDiscoverySubnetNotAllowed:     {"en": "{target} is outside the subnets allowed for active discovery ({allowed})", "fr": "{target} est hors des sous-réseaux autorisés pour la découverte active ({allowed})"},
	CodeDiscoveryIPInvalid:            {"en": "invalid IPv4 address", "fr": "adresse IPv4 invalide"},
	CodeDiscoveryPortsInvalid:         {"en": "invalid port list near \"{value}\": use ports (1-65535) and ranges such as 22,80,8000-8100", "fr": "liste de ports invalide près de « {value} » : utilisez des ports (1-65535) et des plages comme 22,80,8000-8100"},
	CodeDiscoveryTooManyPorts:         {"en": "too many ports: {max} at most per scan", "fr": "trop de ports : {max} au maximum par scan"},
	CodeDiscoveryAgentUnsupported:     {"en": "this host's agent does not support network discovery: update the agent", "fr": "l'agent de cet hôte ne prend pas en charge la découverte réseau : mettez l'agent à jour"},
	CodeDiscoveryScanDisabled:         {"en": "active scanning is disabled on this agent: set allow_network_scan: true in its configuration", "fr": "le scan actif est désactivé sur cet agent : ajoutez allow_network_scan: true à sa configuration"},
	CodeDiscoverySNMPInvalid:          {"en": "invalid or missing SNMP parameter: {field}", "fr": "paramètre SNMP invalide ou manquant : {field}"},
	CodeTopologyChanged: {
		"en": "the network map was changed by someone else since you opened it: reload it, then make your change again",
		"fr": "la carte réseau a été modifiée par quelqu'un d'autre depuis son ouverture : rechargez-la, puis refaites votre modification",
	},
	CodeDiscoveryJobActive:       {"en": "a discovery job is already running on this agent: wait for it to finish or cancel it", "fr": "une découverte est déjà en cours sur cet agent : attendez sa fin ou annulez-la"},
	CodeAPIKeyInvalid:            {"en": "invalid API key", "fr": "clé API invalide"},
	CodeAPIKeyExpired:            {"en": "API key expired", "fr": "clé API expirée"},
	CodeAPIKeyRevoked:            {"en": "API key revoked", "fr": "clé API révoquée"},
	CodeAPIKeyReadOnly:           {"en": "this API key is read-only", "fr": "cette clé API est en lecture seule"},
	CodeAPIKeyRouteForbidden:     {"en": "this endpoint is not available with an API key", "fr": "ce point d'accès n'est pas accessible avec une clé API"},
	CodeAPIKeyRateLimited:        {"en": "rate limit exceeded for this API key", "fr": "limite de requêtes atteinte pour cette clé API"},
	CodeAPIKeyNameInvalid:        {"en": "the key name must be 1 to {max} characters", "fr": "le nom de la clé doit faire entre 1 et {max} caractères"},
	CodeAPIKeyScopeInvalid:       {"en": "the scope must be read or write", "fr": "la portée doit être lecture ou écriture"},
	CodeAPIKeyExpiryInvalid:      {"en": "the validity must be between 0 (never expires) and {max} days", "fr": "la validité doit être comprise entre 0 (sans expiration) et {max} jours"},
	CodeAPIKeyLimitReached:       {"en": "you already have {max} active API keys: revoke one first", "fr": "vous avez déjà {max} clés API actives : révoquez-en une d'abord"},
	CodeAPIKeyNotFound:           {"en": "API key not found", "fr": "clé API introuvable"},
	CodeExposureFindingNotFound:  {"en": "exposure finding not found or already resolved", "fr": "constat d'exposition introuvable ou déjà résolu"},
	CodeLogsUnavailable:          {"en": "the log store is unavailable", "fr": "le stockage des logs est indisponible"},
	CodeLogDetectionNotFound:     {"en": "log detection rule not found", "fr": "règle de détection introuvable"},
	CodeLogDetectionKeyTaken:     {"en": "a detection rule with this key already exists", "fr": "une règle de détection porte déjà cette clé"},
	CodeLogDetectionInvalid:      {"en": "invalid detection rule (key: lowercase letters, digits, _ ; name and query required; window 60\u201386400 s)", "fr": "règle de détection invalide (clé : minuscules, chiffres, _ ; nom et requête requis ; fenêtre 60–86400 s)"},
	CodeLogDetectionBuiltin:      {"en": "a built-in rule cannot be deleted, only disabled", "fr": "une règle intégrée ne peut pas être supprimée, seulement désactivée"},
	CodeExposureAckReasonMissing: {"en": "a reason is required to acknowledge a finding", "fr": "un motif est obligatoire pour acquitter un constat"},
	CodeInventoryTargetNotFound:  {"en": "machine not found", "fr": "machine introuvable"},
	CodeInventoryEnrollBlocked:   {"en": "access revoked by an administrator", "fr": "accès révoqué par un administrateur"},
	CodeInventoryNameInvalid:     {"en": "enter a name of 1 to 100 characters", "fr": "saisissez un nom de 1 à 100 caractères"},
	CodeInventoryCursorInvalid:   {"en": "this page no longer exists: reload the list", "fr": "cette page n'existe plus : rechargez la liste"},
	CodeInventoryKindInvalid:     {"en": "unknown component type", "fr": "type de composant inconnu"},
	CodeInventoryMatchInvalid:    {"en": "unknown search mode", "fr": "mode de recherche inconnu"},
	CodeInventorySearchTooShort:  {"en": "enter at least two characters", "fr": "saisissez au moins deux caractères"},
	CodeInventorySinceInvalid:    {"en": "invalid start date", "fr": "date de début invalide"},
	CodeSecondFactorInvalid:      {"en": "incorrect verification code", "fr": "code de vérification incorrect"},
	CodeSecondFactorBlocked:      {"en": "too many failed attempts: try again in a few minutes", "fr": "trop de tentatives échouées : réessayez dans quelques minutes"},
	CodeProxmoxConnectionGone:    {"en": "Proxmox connection not found or disabled", "fr": "connexion Proxmox introuvable ou désactivée"},
	CodeOAuthRequestGone:         {"en": "this request has expired or was already answered: start again from the application", "fr": "cette demande a expiré ou a déjà reçu une réponse : recommencez depuis l'application"},
	CodeOAuthNotAllowed:          {"en": "your account may not authorize an MCP client: ask an administrator", "fr": "votre compte ne peut pas autoriser de client MCP : demandez à un administrateur"},
	CodeOAuthMFARequired:         {"en": "turn on two-step verification on your account first", "fr": "activez d'abord la double authentification sur votre compte"},
	CodeOAuthNoScope:             {"en": "choose at least one right to give", "fr": "choisissez au moins un droit à donner"},
	CodeOAuthWriteNeedsRead:      {"en": "allowing an application to modify the security watch also requires allowing it to read it", "fr": "autoriser une application à modifier la veille sécurité exige de l'autoriser aussi à la lire"},
	CodeVulnWatchContextConflict: {"en": "the context was changed elsewhere since you opened it: reload it", "fr": "le contexte a été modifié ailleurs depuis son ouverture : rechargez-le"},
	CodeVulnWatchContextInvalid:  {"en": "the context holds 20,000 characters at most, without control or invisible characters", "fr": "le contexte contient 20 000 caractères au plus, sans caractère de contrôle ni invisible"},
	CodeVulnWatchItemNotFound:    {"en": "this vulnerability no longer exists", "fr": "cette vulnérabilité n'existe plus"},
	CodeVulnWatchItemClosed:      {"en": "this vulnerability is already closed: there is no risk left to accept", "fr": "cette vulnérabilité est déjà close : il n'y a plus de risque à accepter"},
	CodeVulnWatchPriorityChanged: {"en": "the priority changed in the meantime: check it before accepting the risk", "fr": "la priorité a changé entre-temps : vérifiez-la avant d'accepter le risque"},
	CodeVulnWatchDecisionInvalid: {"en": "give a reason on one line, 500 characters at most; the review date, if any, is between today and 5 years ahead", "fr": "indiquez un motif sur une ligne, 500 caractères au plus ; la date de révision éventuelle va d'aujourd'hui à 5 ans"},
	CodeVulnWatchCommentInvalid:  {"en": "the comment holds 2,000 characters at most, without control or invisible characters", "fr": "le commentaire contient 2 000 caractères au plus, sans caractère de contrôle ni invisible"},
	CodeGitAccountNotFound:       {"en": "this GitHub connection no longer exists", "fr": "cette connexion GitHub n'existe plus"},
	CodeGitRepositoryNotFound:    {"en": "this repository is no longer tracked", "fr": "ce dépôt n'est plus suivi"},
	CodeGitPullNotFound:          {"en": "this pull request no longer exists", "fr": "cette pull request n'existe plus"},
	CodeGitPublicURL:             {"en": "set the public address of this instance in the settings first", "fr": "renseignez d'abord l'adresse publique de cette instance dans les paramètres"},
	CodeGitStateInvalid:          {"en": "this connection attempt has expired: start again", "fr": "cette tentative de connexion a expiré : recommencez"},
	CodeGitInstallationUnknown:   {"en": "GitHub does not recognise this installation", "fr": "GitHub ne reconnaît pas cette installation"},
	CodeGitURLInvalid:            {"en": "enter the address of a GitHub repository, such as https://github.com/owner/repository", "fr": "saisissez l'adresse d'un dépôt GitHub, par exemple https://github.com/proprietaire/depot"},
	CodeGitRepositoryUnreadable:  {"en": "this repository cannot be read: it does not exist, or it is private and the chosen access does not open it", "fr": "ce dépôt est illisible : il n'existe pas, ou il est privé et l'accès choisi ne l'ouvre pas"},
	CodeGitRepositoryTracked:     {"en": "this repository is already tracked", "fr": "ce dépôt est déjà suivi"},
	CodeGitAccessAmbiguous:       {"en": "choose an account or enter a token, not both", "fr": "choisissez un compte ou saisissez un jeton, pas les deux"},
	CodeGitTokenInvalid:          {"en": "GitHub refuses this token", "fr": "GitHub refuse ce jeton"},
	CodeGitNotInstalled:          {"en": "finish the installation on GitHub first", "fr": "terminez d'abord l'installation sur GitHub"},
	CodeGitRefused:               {"en": "GitHub refused the access: check the connection", "fr": "GitHub a refusé l'accès : vérifiez la connexion"},
	CodeGitRateLimited:           {"en": "GitHub accepts no more requests for now: try again later", "fr": "GitHub n'accepte plus de requêtes pour l'instant : réessayez plus tard"},
	CodeGitUnreachable:           {"en": "GitHub did not answer: try again", "fr": "GitHub n'a pas répondu : réessayez"},
	CodeGitDemo:                  {"en": "GitHub cannot be reached from the demo", "fr": "GitHub n'est pas joignable depuis la démonstration"},
	CodeOAuthGrantNotFound:       {"en": "this access no longer exists", "fr": "cet accès n'existe plus"},
	CodeOAuthRightsChanged:       {"en": "the rights of this access changed meanwhile: check them and start again", "fr": "les droits de cet accès ont changé entre-temps : vérifiez-les et recommencez"},
	CodeOAuthAddByHolder:         {"en": "only the account that gave this access can add a right", "fr": "seul le compte qui a donné cet accès peut ajouter un droit"},
	CodeOAuthScopeNotAllowed:     {"en": "this right cannot be given to this account", "fr": "ce droit ne peut pas être donné à ce compte"},
	CodeOAuthKeepOneRight:        {"en": "keep at least one right: to remove them all, remove the access", "fr": "gardez au moins un droit : pour tous les retirer, coupez l'accès"},
	CodeUserNotFound:             {"en": "user not found", "fr": "utilisateur introuvable"},
	CodeDiscoveryPrefixRange:     {"en": "the prefix must be between /{min} and /{max} (254 addresses max)", "fr": "le préfixe doit être compris entre /{min} et /{max} (254 adresses max)"},
}

// ErrorResponse is the standalone error-response shape used by call sites
// that render an error directly (outside the apperr.Error/respondError
// path), e.g. request-validation checks that fail before a service call.
type ErrorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

// NewErrorResponse builds an ErrorResponse from an i18n key and language.
func NewErrorResponse(errorCode, lang string, params map[string]string) ErrorResponse {
	return ErrorResponse{
		Error: GetMessage(errorCode, lang, params),
		Code:  errorCode,
	}
}

// GetMessage returns the translated message for a catalog key, with any
// {name} placeholders substituted from params. Falls back to DefaultLanguage
// for a language the entry has no text for, and to a generic message for a
// code that isn't in the catalog at all.
func GetMessage(errorCode, lang string, params map[string]string) string {
	msg, found := ErrorCatalog[errorCode]
	if !found {
		// An unknown code means a caller passed a raw string rather than a
		// CodeXxx constant (catalog_test.go proves every constant has an entry).
		// The machine-readable code still reaches the client in the response's
		// `code` field, so nothing is lost by not echoing it as prose here.
		return genericMessage(lang)
	}

	text, ok := msg[normalizeLanguage(lang)]
	if !ok {
		text = msg[DefaultLanguage]
	}
	for name, value := range params {
		text = strings.ReplaceAll(text, "{"+name+"}", value)
	}
	return text
}

// genericMessage is the last resort for an unrecognised code. It reads the
// catalog directly rather than calling GetMessage, which would recurse if
// CodeInternalError were itself missing.
func genericMessage(lang string) string {
	if msg, ok := ErrorCatalog[CodeInternalError]; ok {
		if text, ok := msg[normalizeLanguage(lang)]; ok {
			return text
		}
		if text, ok := msg[DefaultLanguage]; ok {
			return text
		}
	}
	return "internal server error"
}

// normalizeLanguage maps an arbitrary language string onto a supported code,
// falling back to DefaultLanguage.
func normalizeLanguage(lang string) string {
	lower := strings.ToLower(strings.TrimSpace(lang))
	for _, supported := range SupportedLanguages {
		if lower == supported {
			return supported
		}
	}
	return DefaultLanguage
}

// GetLanguageFromAcceptLanguage picks the best supported language from an
// Accept-Language header, honouring quality values — "en;q=0.3, fr;q=0.9"
// resolves to "fr", which naive first-entry parsing gets backwards. Falls back
// to DefaultLanguage when the header is empty, malformed, or asks only for
// languages this catalog doesn't have.
func GetLanguageFromAcceptLanguage(acceptLanguage string) string {
	if strings.TrimSpace(acceptLanguage) == "" {
		return DefaultLanguage
	}

	tags, qualities, err := language.ParseAcceptLanguage(acceptLanguage)
	if err != nil {
		return DefaultLanguage
	}

	best, bestQuality := DefaultLanguage, float32(0)
	for i, tag := range tags {
		// q=0 explicitly rejects a language rather than ranking it last.
		if qualities[i] <= 0 {
			continue
		}
		base, confidence := tag.Base()
		if confidence == language.No {
			continue
		}
		code := base.String()
		for _, supported := range SupportedLanguages {
			if code == supported && qualities[i] > bestQuality {
				best, bestQuality = supported, qualities[i]
			}
		}
	}
	return best
}
