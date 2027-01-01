<template>
  <div class="card">
    <!-- Phone: the whole summary opens the detail -->
    <div
      v-if="isPhone"
      class="px-3 py-2"
      data-test="phone-summary"
      @click="toggle"
    >
      <div class="d-flex align-items-center gap-2">
        <label
          v-if="selecting"
          class="form-check m-0"
          @click.stop
        >
          <input
            type="checkbox"
            class="form-check-input"
            :aria-label="host.name || host.hostname"
            :checked="selected"
            @change="$emit('update:selected', ($event.target as HTMLInputElement).checked)"
          >
        </label>
        <div class="flex-fill min-w-0">
          <router-link
            :to="`/hosts/${host.id}`"
            class="d-inline-block mw-100 text-truncate align-bottom fw-semibold text-reset text-decoration-none"
            @click.stop
          >
            {{ host.name || host.hostname }}
          </router-link>
        </div>
        <span
          class="status flex-shrink-0"
          :class="host.status === 'online' ? 'status-success' : 'status-danger'"
        >
          <span class="status-dot" />
          {{ getEntityStateLabel(host.status) }}
        </span>
        <button
          v-if="aptStatus"
          type="button"
          class="btn btn-icon btn-ghost-secondary flex-shrink-0 me-n2"
          :aria-expanded="expanded"
          :aria-label="expanded ? t('apt.collapse') : t('apt.expandTooltip')"
          @click.stop="toggle"
        >
          <component
            :is="expanded ? IconChevronUp : IconChevronDown"
            :size="20"
            class="icon"
          />
        </button>
      </div>
      <div class="text-secondary small text-truncate">
        {{ address }}
      </div>
      <div
        v-if="hasBadges"
        class="d-flex flex-wrap gap-2 mt-2"
      >
        <AptHostBadges v-bind="badges" />
      </div>
      <div class="d-flex align-items-center gap-2 mt-1">
        <div
          class="flex-fill d-flex flex-wrap column-gap-2 small"
          data-test="phone-figures"
        >
          <span
            v-if="!aptStatus"
            class="text-secondary"
          >{{ t('apt.noAptDataShort') }}</span>
          <span
            v-else-if="!figures.length"
            class="text-success"
          >{{ t('apt.upToDate') }}</span>
          <span
            v-for="figure in figures"
            v-else
            :key="figure.label"
            class="text-secondary"
          ><strong :class="figure.tone">{{ figure.count }}</strong> {{ figure.label }}</span>
        </div>
        <RowActions
          v-if="canRunApt || activeCommand"
          class="flex-shrink-0 me-n2"
          :actions="phoneActions"
          :name="host.name || host.hostname || ''"
        />
      </div>
    </div>

    <!-- Header: identity + status + per-host actions -->
    <div
      v-else
      class="card-header"
    >
      <div class="d-flex align-items-center gap-2 gap-lg-3 flex-wrap w-100">
        <label
          class="form-check m-0"
          :class="{ 'd-none d-md-block': !selecting }"
        >
          <input
            type="checkbox"
            class="form-check-input"
            :checked="selected"
            @change="$emit('update:selected', ($event.target as HTMLInputElement).checked)"
          >
          <span class="form-check-label" />
        </label>
        <div class="col col-lg-auto flex-lg-fill min-w-0">
          <div class="d-flex align-items-center gap-2 flex-wrap">
            <router-link
              :to="`/hosts/${host.id}`"
              class="fw-semibold text-reset text-decoration-none"
            >
              {{ host.name || host.hostname }}
            </router-link>
            <span
              v-if="host.name && host.hostname && host.name !== host.hostname"
              class="text-secondary small"
            >
              {{ host.hostname }}
            </span>
            <span class="text-muted small">{{ host.ip_address }}</span>
          </div>
        </div>
        <span :class="host.status === 'online' ? 'status status-success' : 'status status-danger'">
          <span :class="['status-dot', host.status === 'online' ? 'status-dot-animated' : '']" />
          <span>{{ getEntityStateLabel(host.status) }}</span>
        </span>
        <AptHostBadges
          v-bind="badges"
          :uu-status="uuStatus"
        />
        <button
          v-if="activeCommand"
          type="button"
          class="btn btn-icon btn-ghost-secondary flex-shrink-0 order-1 order-lg-0"
          :class="compact ? '' : 'btn-sm'"
          :title="t('apt.viewLiveLogs')"
          :aria-label="t('apt.viewLiveLogs')"
          @click="$emit('watch-command', activeCommand)"
        >
          <IconList
            :size="16"
            class="icon icon-sm"
          />
        </button>
        <div
          v-if="canRunApt"
          class="d-flex flex-wrap flex-lg-nowrap gap-1 flex-shrink-0 col-12 col-lg-auto order-2 order-lg-0"
        >
          <div
            class="btn-group flex-fill"
            :class="compact ? '' : 'btn-group-sm'"
          >
            <button
              v-for="command in COMMANDS"
              :key="command.name"
              type="button"
              class="btn"
              :class="[command.button, { 'px-2': compact }]"
              :disabled="isCmdLoading"
              @click="$emit('run-cmd', command.name)"
            >
              <span
                v-if="cmdLoading === command.name"
                class="spinner-border spinner-border-sm me-1"
                role="status"
              />
              {{ command.name }}
            </button>
          </div>
          <button
            type="button"
            class="btn btn-icon"
            :class="compact ? '' : 'btn-sm'"
            :title="t('apt.scheduleModalTitle')"
            :aria-label="t('apt.scheduleModalTitle')"
            @click="$emit('schedule')"
          >
            <IconCalendar
              :size="16"
              class="icon icon-sm"
            />
          </button>
        </div>
        <span
          v-else
          class="text-secondary small flex-shrink-0 order-2 order-lg-0"
        >{{ t('apt.readOnlyMode') }}</span>
        <button
          v-if="aptStatus"
          type="button"
          class="btn btn-icon btn-ghost-secondary flex-shrink-0 ms-auto order-1 order-lg-0"
          :class="compact ? '' : 'btn-sm'"
          :aria-expanded="expanded"
          :title="expanded ? t('apt.collapse') : t('apt.expandTooltip')"
          :aria-label="expanded ? t('apt.collapse') : t('apt.expandTooltip')"
          @click="$emit('update:expanded', !expanded)"
        >
          <component
            :is="expanded ? IconChevronUp : IconChevronDown"
            :size="16"
          />
        </button>
      </div>
    </div>

    <!-- Body: KPI + CVE + packages + history -->
    <div
      v-if="!isPhone || (expanded && aptStatus)"
      class="card-body"
      :class="{ 'px-3 py-2 border-top': isPhone }"
    >
      <!-- No data -->
      <div
        v-if="!aptStatus"
        class="text-secondary small"
      >
        {{ t('apt.noAptDataIntro') }} <strong>apt update</strong> {{ t('apt.noAptDataOutro') }}
      </div>

      <template v-else>
        <!-- KPI stats (always visible) -->
        <div
          v-if="!isPhone"
          class="row g-2 mb-1"
        >
          <div class="col-4 col-lg-3">
            <div
              class="text-center p-2 rounded"
              :class="(aptStatus.pending_packages ?? 0) > 0 ? 'bg-warning-lt' : 'bg-success-lt'"
            >
              <div
                class="fs-3 fw-bold lh-1 mb-1"
                :class="(aptStatus.pending_packages ?? 0) > 0 ? 'text-warning' : 'text-success'"
              >
                {{ aptStatus.pending_packages ?? 0 }}
              </div>
              <div class="text-secondary small">
                {{ t('apt.pendingLabel') }}
              </div>
            </div>
          </div>
          <div class="col-4 col-lg-3">
            <div
              class="text-center p-2 rounded"
              :class="(aptStatus.security_updates ?? 0) > 0 ? 'bg-danger-lt' : 'bg-secondary-lt'"
            >
              <div
                class="fs-3 fw-bold lh-1 mb-1"
                :class="(aptStatus.security_updates ?? 0) > 0 ? 'text-danger' : 'text-secondary'"
              >
                {{ aptStatus.security_updates ?? 0 }}
              </div>
              <div class="text-secondary small">
                {{ t('apt.securityLabel') }}
                <span
                  v-if="problems.length"
                  class="d-block text-warning"
                >{{ t('apt.repositories.incomplete') }}</span>
              </div>
            </div>
          </div>
          <div class="col-4 col-lg-3">
            <div
              class="text-center p-2 rounded"
              :class="cveList.length
                ? (hasCriticalCve ? 'bg-danger-lt' : 'bg-warning-lt')
                : 'bg-secondary-lt'"
            >
              <div
                class="fs-3 fw-bold lh-1 mb-1"
                :class="cveList.length
                  ? (hasCriticalCve ? 'text-danger' : 'text-warning')
                  : 'text-secondary'"
              >
                {{ cveCount }}
              </div>
              <div class="text-secondary small">
                {{ t('apt.cveLabel') }}
              </div>
            </div>
          </div>
          <div class="col-12 col-lg-3">
            <div class="d-flex d-lg-block justify-content-around gap-2 text-center p-2 rounded bg-secondary-lt">
              <div class="mb-lg-2">
                <div class="text-secondary small">
                  {{ t('apt.lastAptUpdate') }}
                </div>
                <div class="fw-semibold small lh-1">
                  {{ aptStatus.last_update ? formatDate(aptStatus.last_update) : t('common.never') }}
                </div>
              </div>
              <div>
                <div class="text-secondary small">
                  {{ t('apt.lastUpgrade') }}
                </div>
                <div class="fw-semibold small lh-1">
                  {{ aptStatus.last_upgrade ? formatDate(aptStatus.last_upgrade) : t('common.never') }}
                </div>
              </div>
            </div>
          </div>
        </div>

        <div
          v-else
          class="small text-secondary"
        >
          <div>{{ t('apt.lastAptUpdate') }} : {{ aptStatus.last_update ? formatDate(aptStatus.last_update) : t('common.never') }}</div>
          <div>{{ t('apt.lastUpgrade') }} : {{ aptStatus.last_upgrade ? formatDate(aptStatus.last_upgrade) : t('common.never') }}</div>
          <div v-if="agentOutdated">
            {{ t('apt.agentOutdatedTooltip', { version: host.agent_version || '?', latest: latestAgentVersion }) }}
          </div>
        </div>

        <!-- Expandable detail -->
        <template v-if="expanded">
          <!-- Automatic updates (summary) -->
          <div
            v-if="uuStatus"
            class="mt-3 mb-3 d-flex align-items-center gap-2 flex-wrap small"
          >
            <span class="fw-semibold text-secondary">{{ t('apt.autoUpdatesSummaryLabel') }}</span>
            <span
              v-if="!uuStatus.installed"
              class="badge bg-secondary-lt text-secondary"
            >{{ t('apt.notInstalled') }}</span>
            <template v-else>
              <span
                class="badge"
                :class="uuStatus.enabled ? 'bg-success-lt text-success' : 'bg-secondary-lt text-secondary'"
              >{{ uuStatus.enabled ? t('apt.enabledBadge') : t('apt.disabledBadge') }}</span>
              <span
                v-if="uuStatus.last_run_at"
                class="text-secondary"
              >{{ t('apt.lastRunAt', { date: formatDate(uuStatus.last_run_at) }) }}</span>
            </template>
          </div>

          <!-- CVE -->
          <div
            v-if="cveList.length"
            class="mt-3 mb-3"
          >
            <CVEList
              :cve-list="cveList"
              :show-max-severity="!isPhone"
              :always-expanded="false"
              :initially-collapsed="false"
              :limit="3"
            />
          </div>

          <!-- Paquets en attente -->
          <AptPendingPackagesList
            :packages="packages"
            :preview-count="isPhone ? 5 : 15"
          />

          <!-- History (last 2 commands) -->
          <div
            v-if="history?.length"
            class="border-top pt-2"
          >
            <div class="d-flex align-items-center justify-content-between mb-1">
              <span class="small fw-semibold text-secondary">{{ t('apt.lastCommands') }}</span>
              <router-link
                v-if="can('commands.read')"
                to="/audit?module=apt"
                class="small text-secondary text-decoration-none"
              >
                {{ t('apt.fullHistory') }}
              </router-link>
            </div>
            <div
              v-for="cmd in history.slice(0, 2)"
              :key="cmd.id"
              class="d-flex align-items-center gap-2 py-1"
            >
              <div class="flex-fill min-w-0 d-flex align-items-center gap-2 flex-wrap">
                <code class="small">{{ aptCommandLabel(cmd.action) }}</code>
                <span :class="statusClass(cmd.status)">{{ statusLabel(cmd.status) }}</span>
                <span class="text-secondary small flex-shrink-0">{{ formatDate(cmd.created_at ?? "") }}</span>
                <span
                  v-if="cmd.triggered_by"
                  class="text-muted small flex-shrink-0"
                >· {{ cmd.triggered_by }}</span>
              </div>
              <button
                type="button"
                class="btn btn-icon btn-sm btn-ghost-secondary ms-auto flex-shrink-0"
                :title="t('apt.viewLogs')"
                :aria-label="t('apt.viewLogs')"
                @click="$emit('watch-command', cmd)"
              >
                <IconList
                  :size="16"
                  class="icon icon-sm"
                />
              </button>
            </div>
          </div>
        </template>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconArrowBigUpLines, IconCalendar, IconChevronDown, IconChevronUp, IconDownload, IconList, IconRefresh } from '@tabler/icons-vue'
import AptHostBadges from './AptHostBadges.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import CVEList from './CVEList.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'
import { useDateFormatter } from '../../composables/useDateFormatter'
import { useStatusBadge } from '../../composables/useStatusBadge'
import { getEntityStateLabel, getExecutionStateLabel } from '../../utils/statusClasses'
import AptPendingPackagesList from './AptPendingPackagesList.vue'
import { aptCommandLabel, repositoryProblems } from '../../utils/aptRepositories'
import type { Host } from '../../types/host'
import type { UnattendedUpgradesDB } from '../../types/ws'
import { countCves, normalizeCveSeverity } from '../../utils/cveSeverity'
import { can } from '../../shared/auth'

interface CveInfo { id?: string; severity?: string; [key: string]: unknown }
interface AptStatusView {
  pending_packages?: number
  security_updates?: number
  last_update?: string
  last_upgrade?: string
  cve_list?: unknown
  package_list?: unknown
  [key: string]: unknown
}
interface AptCommandRow {
  id: string
  action?: string
  status?: string
  created_at?: string
  triggered_by?: string
  [key: string]: unknown
}

const props = defineProps<{
  host: Host
  aptStatus: AptStatusView | undefined
  history: AptCommandRow[] | undefined
  expanded: boolean
  selected: boolean
  /** On a phone, the selection box only shows while selecting. */
  selecting?: boolean
  canRunApt: boolean
  cmdLoading: string | null | undefined
  enriching?: boolean
  uuStatus?: UnattendedUpgradesDB | undefined
  agentOutdated?: boolean
  latestAgentVersion?: string
}>()

const emit = defineEmits<{
  (e: 'update:selected', value: boolean): void
  (e: 'update:expanded', value: boolean): void
  (e: 'run-cmd', command: string): void
  (e: 'schedule'): void
  (e: 'watch-command', cmd: AptCommandRow): void
}>()

const { t } = useI18n()
// Finger-sized buttons under 992 px, the small ones with a mouse.
const isPhone = useMediaQuery('(max-width: 767.98px)')
const compact = useMediaQuery('(max-width: 991.98px)')
const { formatRelativeDate } = useDateFormatter()
const { getStatusBadgeClass } = useStatusBadge()

const activeCommand = computed(() =>
  props.history?.find((cmd) => cmd.status === 'pending' || cmd.status === 'running')
)
const isCmdLoading = computed(() => !!props.cmdLoading || !!activeCommand.value)

function parseJsonArray<T = unknown>(value: unknown): T[] {
  if (!value) return []
  try {
    const parsed = typeof value === 'string' ? JSON.parse(value) : value
    return Array.isArray(parsed) ? (parsed as T[]) : []
  } catch {
    return []
  }
}

const problems = computed(() => repositoryProblems(props.aptStatus))
const cveList = computed(() => parseJsonArray<CveInfo>(props.aptStatus?.cve_list))
const packages = computed(() => parseJsonArray<string>(props.aptStatus?.package_list))

const cveCount = computed(() => countCves(cveList.value))
const hasCriticalCve = computed(() => cveList.value.some((cve) => normalizeCveSeverity(cve.severity) === 'CRITICAL'))

const badges = computed(() => ({
  hostId: props.host.id,
  agentVersion: props.host.agent_version,
  latestAgentVersion: props.latestAgentVersion,
  agentOutdated: props.agentOutdated,
  problemCount: problems.value.length,
  activeCommand: activeCommand.value,
  enriching: props.enriching,
  rebootRequired: props.uuStatus?.reboot_required,
}))
const hasBadges = computed(() => {
  const b = badges.value
  return !!(b.agentOutdated || b.problemCount || b.activeCommand || b.enriching || b.rebootRequired)
})

const address = computed(() => {
  const { name, hostname, ip_address: ip } = props.host
  return [name && hostname !== name ? hostname : '', ip].filter(Boolean).join(' · ')
})

const figures = computed(() => [
    { count: props.aptStatus?.pending_packages ?? 0, label: t('apt.pendingLabel'), tone: 'text-body' },
    { count: props.aptStatus?.security_updates ?? 0, label: t('apt.securityLabel'), tone: 'text-danger' },
    { count: cveCount.value, label: t('apt.cveLabel'), tone: hasCriticalCve.value ? 'text-danger' : 'text-warning' },
].filter((figure) => figure.count > 0))

const COMMANDS = [
  { name: 'update', button: '', icon: IconRefresh },
  { name: 'upgrade', button: 'btn-outline-primary', icon: IconDownload },
  { name: 'dist-upgrade', button: 'btn-outline-danger', icon: IconArrowBigUpLines, tone: 'danger' as const },
]

// The command the host needs now; none when it is up to date or cannot be reached.
const suggested = computed(() => {
  if (activeCommand.value || props.host.status !== 'online') return ''
  if (!props.aptStatus) return 'update'
  return (props.aptStatus.pending_packages ?? 0) > 0 ? 'upgrade' : ''
})

const phoneActions = computed<RowAction[]>(() => {
  const running = activeCommand.value
  const output: RowAction[] = running
    ? [{ key: 'output', label: t('apt.bulkRunOutput'), icon: IconList, primary: true, run: () => emit('watch-command', running) }]
    : []
  if (!props.canRunApt) return output
  return [
    ...output,
    ...COMMANDS.map(({ name, icon, tone }) => ({
      key: name,
      label: name === suggested.value ? name : `apt ${name}`,
      icon,
      tone,
      primary: name === suggested.value,
      disabled: isCmdLoading.value,
      loading: props.cmdLoading === name,
      run: () => emit('run-cmd', name),
    })),
    { key: 'schedule', label: t('apt.scheduleModalTitle'), icon: IconCalendar, run: () => emit('schedule') },
  ]
})

function toggle(): void {
  if (props.aptStatus) emit('update:expanded', !props.expanded)
}

function formatDate(date: string | undefined): string {
  return formatRelativeDate(date)
}

function statusLabel(status?: string): string {
  return getExecutionStateLabel(status)
}

function statusClass(status: string | undefined): string {
  return getStatusBadgeClass(status, 'badge bg-warning-lt text-warning')
}
</script>
