import { ref, Ref } from 'vue'
import { getAlertMetricMeta, isUPSMetric } from '../utils/alertMetrics'

function isProxmoxMetric(metric: string): boolean {
  return getAlertMetricMeta(metric).category === 'proxmox'
}

function isSyntheticMetric(metric: string): boolean {
  return getAlertMetricMeta(metric).category === 'synthetic'
}

function isDockerMetric(metric: string): boolean {
  return getAlertMetricMeta(metric).category === 'docker'
}

function isProxmoxGuestMetric(metric: string): boolean {
  return metric === 'proxmox_guest_cpu_percent' || metric === 'proxmox_guest_memory_percent'
}

function isProxmoxDiskMetric(metric: string): boolean {
  return metric === 'proxmox_disk_failed_count' || metric === 'proxmox_disk_min_wearout_percent'
}

function isProxmoxCountMetric(metric: string): boolean {
  const meta = getAlertMetricMeta(metric)
  return meta.category === 'proxmox' && meta.unit === '' && metric !== 'proxmox_auth_failures_recent'
}

/** Why the thresholds of a UPS rule are 1 or 2: the metric is 0 or 1, so 1 fires and 2 never does. */
export function upsThresholds(severity: 'warn' | 'crit'): Pick<AlertRuleFormData, 'threshold_warn' | 'threshold_crit'> {
  return { threshold_warn: 1, threshold_crit: severity === 'crit' ? 1 : 2 }
}

interface CommandTrigger {
  module: string
  action: string
  target: string
}

interface AlertRuleFormActions {
  channels: string[]
  smtp_to: string
  ntfy_topic: string
  cooldown: number
  escalate_after_minutes: number
  command_trigger?: CommandTrigger
}

interface ProxmoxScope {
  scope_mode: string
  connection_id: string
  node_id: string
  storage_id: string
  guest_id: string
  disk_id: string
}

export interface DockerScope {
  scope_mode: string   // 'host' | 'container' | 'compose_project'
  host_id: string
  // container_id is the legacy single-container field (still accepted by the
  // server for rules saved before multi-select existed). The form only ever
  // reads/writes container_ids now — see hydrateFormFromRule's migration.
  container_id: string
  container_ids: string[]
  project_name: string
  warn_states: string[]  // container states triggering warn alert (docker_container_state)
  crit_states: string[]  // container states triggering crit alert (docker_container_state)
}

/**
 * How an agent rule picks its hosts: one host, every host, the current
 * members of a host group, or every host carrying one of the tags. Resolved
 * by the server on every evaluation.
 */
export type AgentTargetType = 'host' | 'all' | 'group' | 'tag'

export type AlertRuleSource = 'agent' | 'proxmox' | 'synthetic' | 'docker' | 'ups'

export interface AlertRuleFormData {
  name: string
  enabled: boolean
  source_type: AlertRuleSource
  target_type: AgentTargetType
  host_id: string | null
  host_group_id: string | null
  target_tags: string[]
  proxmox_scope: ProxmoxScope
  docker_scope: DockerScope
  // An empty ups_id watches every UPS.
  ups_scope: { ups_id: string }
  metric: string
  operator: string
  threshold_warn: number
  threshold_crit: number
  threshold_clear_warn?: number
  threshold_clear_crit?: number
  duration: number
  // baseline_window_seconds is only meaningful for bandwidth_vs_rolling_avg
  // (one of 3600/21600/86400 = 1h/6h/24h) — undefined for every other
  // metric, same as threshold_clear_warn/crit above.
  baseline_window_seconds?: number
  actions: AlertRuleFormActions
}

export interface AlertRuleInput {
  name?: string
  enabled?: boolean
  source_type?: AlertRuleSource
  target_type?: string
  host_id?: string | null
  host_group_id?: string | null
  target_tags?: string[] | null
  metric?: string
  proxmox_scope?: Partial<ProxmoxScope>
  docker_scope?: Partial<DockerScope>
  ups_scope?: { ups_id?: string }
  operator?: string
  threshold_warn?: number
  threshold_crit?: number
  threshold_clear_warn?: number
  threshold_clear_crit?: number
  duration_seconds?: number
  baseline_window_seconds?: number
  actions?: {
    channels?: string[]
    smtp_to?: string
    ntfy_topic?: string
    cooldown?: number
    escalate_after_minutes?: number
    command_trigger?: Partial<CommandTrigger>
  }
}

interface AlertRulePayload extends Omit<AlertRuleFormData, 'proxmox_scope' | 'docker_scope' | 'ups_scope' | 'threshold_clear_warn' | 'threshold_clear_crit' | 'target_type' | 'host_group_id' | 'target_tags'> {
  // Only sent for agent rules; Docker/Proxmox/synthetic rules carry their own scope.
  target_type?: AgentTargetType
  host_group_id?: string | null
  target_tags?: string[]
  proxmox_scope: ProxmoxScope | null
  docker_scope: DockerScope | null
  ups_scope: { ups_id: string } | null
  threshold_clear_warn: number | null
  threshold_clear_crit: number | null
}

export const CHAT_CHANNELS = ['slack', 'teams', 'discord']

interface AlertRuleFormApi {
  form: Ref<AlertRuleFormData>
  channelSmtp: Ref<boolean>
  channelNtfy: Ref<boolean>
  channelBrowser: Ref<boolean>
  channelChat: Ref<string[]>
  commandTriggerEnabled: Ref<boolean>
  defaultCommandTrigger: () => CommandTrigger
  defaultForm: () => AlertRuleFormData
  hydrateFormFromRule: (rule: AlertRuleInput | null) => void
  onMetricChange: () => void
  buildPayload: () => AlertRulePayload
}

const TARGET_TYPES: AgentTargetType[] = ['host', 'all', 'group', 'tag']

// Rules saved before targeting existed have no target_type: a host_id means
// that host, no host_id means every host (same derivation as the server).
function resolveTargetType(rule: AlertRuleInput): AgentTargetType {
  if (TARGET_TYPES.includes(rule.target_type as AgentTargetType)) return rule.target_type as AgentTargetType
  return rule.host_id ? 'host' : 'all'
}

function normalizeOptionalNumber(value: unknown): number | undefined {
  if (value === null || value === undefined || value === '') return undefined
  const n = Number(value)
  return Number.isFinite(n) ? n : undefined
}

export function useAlertRuleForm(): AlertRuleFormApi {
  const channelSmtp: Ref<boolean> = ref(false)
  const channelNtfy: Ref<boolean> = ref(false)
  const channelBrowser: Ref<boolean> = ref(false)
  // Slack/Teams/Discord webhook channels selected for the rule.
  const channelChat: Ref<string[]> = ref([])
  const commandTriggerEnabled: Ref<boolean> = ref(false)

  const defaultCommandTrigger = (): CommandTrigger => ({ module: 'processes', action: 'list', target: '' })
  const defaultForm = (): AlertRuleFormData => ({
    name: '',
    enabled: true,
    source_type: 'agent',
    target_type: 'all',
    host_id: null,
    host_group_id: null,
    target_tags: [],
    metric: 'cpu',
    proxmox_scope: {
      scope_mode: 'global',
      connection_id: '',
      node_id: '',
      storage_id: '',
      guest_id: '',
      disk_id: '',
    },
    docker_scope: {
      scope_mode: 'host',
      host_id: '',
      container_id: '',
      container_ids: [],
      project_name: '',
      warn_states: [],
      crit_states: [],
    },
    ups_scope: { ups_id: '' },
    operator: '>',
    threshold_warn: 70,
    threshold_crit: 85,
    threshold_clear_warn: undefined,
    threshold_clear_crit: undefined,
    duration: 300,
    baseline_window_seconds: undefined,
    actions: {
      channels: [],
      smtp_to: '',
      ntfy_topic: '',
      cooldown: 3600,
      escalate_after_minutes: 0,
      command_trigger: defaultCommandTrigger(),
    },
  })

  const form: Ref<AlertRuleFormData> = ref(defaultForm())
  // The thresholds of a UPS rule mean nothing on another metric.
  let hasUPSThresholds = false

  function hydrateFormFromRule(rule: AlertRuleInput | null): void {
    hasUPSThresholds = isUPSMetric(rule?.metric ?? '')
    if (!rule) {
      form.value = defaultForm()
      channelSmtp.value = false
      channelNtfy.value = false
      channelChat.value = []
      channelBrowser.value = false
      commandTriggerEnabled.value = false
      return
    }

    const actions = rule.actions || {}
    const scope = rule.proxmox_scope || {}
    const dscope = rule.docker_scope || {}
    const commandTrigger = actions.command_trigger
    const metric = rule.metric ?? 'cpu'

    form.value = {
      name: rule.name || '',
      enabled: rule.enabled ?? true,
      source_type:
        rule.source_type ||
        (isUPSMetric(metric) ? 'ups' : isDockerMetric(metric) ? 'docker' : isProxmoxMetric(metric) ? 'proxmox' : isSyntheticMetric(metric) ? 'synthetic' : 'agent'),
      target_type: resolveTargetType(rule),
      host_id: rule.host_id ?? null,
      host_group_id: rule.host_group_id ?? null,
      target_tags: rule.target_tags ?? [],
      metric,
      proxmox_scope: {
        scope_mode: scope.scope_mode || 'global',
        connection_id: scope.connection_id || '',
        node_id: scope.node_id || '',
        storage_id: scope.storage_id || '',
        guest_id: scope.guest_id || '',
        disk_id: scope.disk_id || '',
      },
      docker_scope: {
        scope_mode: dscope.scope_mode || 'host',
        host_id: dscope.host_id || '',
        container_id: dscope.container_id || '',
        // Transparent migration: a rule saved before multi-select existed
        // only has the legacy singular container_id — surface it as a
        // one-element array so the checkbox list opens with it pre-checked,
        // same effective scope as before, no data rewrite needed.
        container_ids:
          dscope.container_ids && dscope.container_ids.length > 0
            ? dscope.container_ids
            : dscope.container_id
              ? [dscope.container_id]
              : [],
        project_name: dscope.project_name || '',
        warn_states: dscope.warn_states || [],
        crit_states: dscope.crit_states || [],
      },
      ups_scope: { ups_id: rule.ups_scope?.ups_id || '' },
      operator: rule.operator ?? '>',
      threshold_warn: rule.threshold_warn ?? 70,
      threshold_crit: rule.threshold_crit ?? 85,
      threshold_clear_warn: rule.threshold_clear_warn,
      threshold_clear_crit: rule.threshold_clear_crit,
      duration: rule.duration_seconds ?? 300,
      baseline_window_seconds: rule.baseline_window_seconds ?? (metric === 'bandwidth_vs_rolling_avg' ? 3600 : undefined),
      actions: {
        channels: actions.channels || [],
        smtp_to: actions.smtp_to || '',
        ntfy_topic: actions.ntfy_topic || '',
        cooldown: actions.cooldown ?? 3600,
        escalate_after_minutes: actions.escalate_after_minutes ?? 0,
        command_trigger: commandTrigger
          ? {
              module: commandTrigger.module ?? 'processes',
              action: commandTrigger.action ?? 'list',
              target: commandTrigger.target || '',
            }
          : defaultCommandTrigger(),
      },
    }

    channelSmtp.value = actions.channels?.includes('smtp') || false
    channelNtfy.value = actions.channels?.includes('ntfy') || false
    channelBrowser.value = actions.channels?.includes('browser') || false
    channelChat.value = CHAT_CHANNELS.filter(c => actions.channels?.includes(c))
    commandTriggerEnabled.value = !!commandTrigger
  }

  function onMetricChange(): void {
    if (isUPSMetric(form.value.metric)) {
      form.value.source_type = 'ups'
      form.value.host_id = null
      form.value.operator = '>='
      form.value.threshold_clear_warn = undefined
      form.value.threshold_clear_crit = undefined
      form.value.baseline_window_seconds = undefined
      if (!hasUPSThresholds) {
        Object.assign(form.value, upsThresholds('crit'), { duration: 0 })
        // The silence covers the whole rule: it would hide a second power cut, or a second UPS.
        form.value.actions.cooldown = 0
      }
      hasUPSThresholds = true
      return
    }
    if (hasUPSThresholds) {
      hasUPSThresholds = false
      const { operator, threshold_warn, threshold_crit, duration } = defaultForm()
      Object.assign(form.value, { operator, threshold_warn, threshold_crit, duration })
      form.value.actions.cooldown = defaultForm().actions.cooldown
    }

    if (form.value.metric === 'heartbeat_timeout') {
      form.value.source_type = 'agent'
      form.value.operator = '>'
      if (!form.value.threshold_crit || form.value.threshold_crit === 85) {
        form.value.threshold_warn = 240
        form.value.threshold_crit = 300
      }
      form.value.duration = 0
      return
    }

    if (isDockerMetric(form.value.metric)) {
      form.value.source_type = 'docker'
      form.value.host_id = null
      if (form.value.metric === 'docker_container_state') {
        // Thresholds are internal: 0.5 (warn fires at 1.0), 1.5 (crit fires at 2.0), always operator >
        form.value.operator = '>'
        form.value.threshold_warn = 0.5
        form.value.threshold_crit = 1.5
        form.value.threshold_clear_warn = undefined
        form.value.threshold_clear_crit = undefined
        form.value.duration = 0
        if (form.value.docker_scope.warn_states.length === 0 && form.value.docker_scope.crit_states.length === 0) {
          form.value.docker_scope.warn_states = ['paused', 'restarting']
          form.value.docker_scope.crit_states = ['exited', 'dead']
        }
      } else if (form.value.metric === 'docker_compose_degraded_services') {
        form.value.docker_scope.scope_mode = 'compose_project'
        form.value.docker_scope.container_id = ''
        form.value.docker_scope.container_ids = []
        form.value.operator = '>='
        form.value.threshold_warn = 1
        form.value.threshold_crit = 1
        form.value.threshold_clear_warn = undefined
        form.value.threshold_clear_crit = undefined
        form.value.duration = 0
      }
    } else if (isProxmoxMetric(form.value.metric)) {
      form.value.source_type = 'proxmox'
      form.value.host_id = null

      if (isProxmoxGuestMetric(form.value.metric)) {
        form.value.proxmox_scope.scope_mode = 'guest'
      } else if (isProxmoxDiskMetric(form.value.metric)) {
        form.value.proxmox_scope.scope_mode = 'disk'
      } else if (form.value.proxmox_scope.scope_mode === 'guest' || form.value.proxmox_scope.scope_mode === 'disk'
        || (form.value.proxmox_scope.scope_mode === 'node' && form.value.metric.startsWith('pve_firewall_'))) {
        form.value.proxmox_scope.scope_mode = 'global'
        form.value.proxmox_scope.guest_id = ''
        form.value.proxmox_scope.disk_id = ''
      }
    } else if (isSyntheticMetric(form.value.metric)) {
      form.value.source_type = 'synthetic'
      form.value.host_id = null
    } else {
      form.value.source_type = 'agent'
    }

    if (form.value.metric === 'proxmox_disk_min_wearout_percent') {
      form.value.operator = '<'
      if (!form.value.threshold_crit || form.value.threshold_crit === 85) {
        form.value.threshold_warn = 25
        form.value.threshold_crit = 20
      }
      return
    }

    if (isProxmoxCountMetric(form.value.metric)) {
      form.value.operator = '>'
      if (!form.value.threshold_crit || form.value.threshold_crit === 85) {
        form.value.threshold_warn = 0.3
        form.value.threshold_crit = 0.5
      }
      form.value.duration = 0
      return
    }

    if (form.value.metric === 'status_offline' || form.value.metric === 'disk_smart_status') {
      form.value.operator = '>'
      form.value.threshold_warn = 0.5
      form.value.threshold_crit = 0.5
      form.value.duration = 0
    }

    if (form.value.metric === 'bandwidth_vs_rolling_avg') {
      form.value.operator = '>'
      if (!form.value.threshold_crit || form.value.threshold_crit === 85) {
        form.value.threshold_warn = 150
        form.value.threshold_crit = 200
      }
      form.value.duration = 0
      if (!form.value.baseline_window_seconds) {
        form.value.baseline_window_seconds = 3600
      }
    } else {
      // Only bandwidth_vs_rolling_avg understands this field — clear it for
      // every other metric so a stale value from a previous selection never
      // gets submitted (server-side validateBaselineWindow rejects a non-nil
      // value on any other metric).
      form.value.baseline_window_seconds = undefined
    }
  }

  function buildPayload(): AlertRulePayload {
    const channels: string[] = []
    if (channelSmtp.value) channels.push('smtp')
    if (channelNtfy.value) channels.push('ntfy')
    if (channelBrowser.value) channels.push('browser')
    channels.push(...channelChat.value)

    const actions: AlertRuleFormActions = {
      ...form.value.actions,
      channels,
    }

    // A UPS is not a host: there is nowhere to run a command.
    if (!commandTriggerEnabled.value || form.value.source_type === 'ups') {
      delete actions.command_trigger
    }

    const thresholdClearWarn = normalizeOptionalNumber(form.value.threshold_clear_warn) ?? null
    const thresholdClearCrit = normalizeOptionalNumber(form.value.threshold_clear_crit) ?? null

    const { target_type: targetType, host_group_id: hostGroupId, target_tags: targetTags, ...rest } = form.value
    const target: Pick<AlertRulePayload, 'target_type' | 'host_id' | 'host_group_id' | 'target_tags'> =
      form.value.source_type === 'agent'
        ? {
            target_type: targetType,
            host_id: targetType === 'host' ? form.value.host_id : null,
            host_group_id: targetType === 'group' ? hostGroupId : null,
            target_tags: targetType === 'tag' ? [...targetTags] : [],
          }
        : { host_id: form.value.host_id }

    return {
      ...rest,
      ...target,
      threshold_clear_warn: thresholdClearWarn,
      threshold_clear_crit: thresholdClearCrit,
      source_type: form.value.source_type,
      proxmox_scope: isProxmoxMetric(form.value.metric) ? { ...form.value.proxmox_scope } : null,
      docker_scope: isDockerMetric(form.value.metric) ? { ...form.value.docker_scope } : null,
      ups_scope: isUPSMetric(form.value.metric) ? { ...form.value.ups_scope } : null,
      actions,
    }
  }

  return {
    form,
    channelSmtp,
    channelNtfy,
    channelBrowser,
    channelChat,
    commandTriggerEnabled,
    defaultCommandTrigger,
    defaultForm,
    hydrateFormFromRule,
    onMetricChange,
    buildPayload,
  }
}

