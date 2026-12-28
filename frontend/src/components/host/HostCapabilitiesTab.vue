<template>
  <div>
    <!-- Agent version & capability summary -->
    <div class="card mb-3">
      <div class="card-body">
        <div class="d-flex flex-wrap align-items-start justify-content-between gap-3">
          <div>
            <h3 class="card-title mb-1">
              {{ t('host.capabilitiesSummaryTitle') }}
            </h3>
            <p class="text-secondary small mb-2">
              {{ t('host.capabilitiesSummarySubtitle') }}
            </p>
            <div class="d-flex flex-wrap align-items-center gap-2">
              <span class="badge bg-success-lt text-success">
                {{ t('host.capabilitiesEnabledCount', { count: enabledCount }, enabledCount) }}
              </span>
              <span class="badge bg-secondary-lt text-secondary">
                {{ t('host.capabilitiesDisabledCount', { count: disabledCount }, disabledCount) }}
              </span>
              <span
                v-if="unavailableCount > 0"
                class="badge bg-azure-lt text-azure"
              >
                {{ t('host.capabilitiesUnavailableCount', { count: unavailableCount }, unavailableCount) }}
              </span>
              <span
                v-if="issuesCount > 0"
                class="badge bg-warning-lt text-warning"
              >
                {{ t('host.capabilitiesIssuesCount', { count: issuesCount }, issuesCount) }}
              </span>
            </div>
          </div>

          <div class="d-flex flex-column align-items-sm-end gap-2">
            <div class="d-flex align-items-center gap-2 flex-wrap">
              <span class="text-secondary small">{{ t('host.capabilitiesAgentVersion') }} :</span>
              <code>{{ agentVersion || '—' }}</code>
              <span
                v-if="agentVersion && isUpToDate"
                class="badge bg-success-lt text-success"
              >
                {{ t('host.capabilitiesUpToDate') }}
              </span>
              <span
                v-else-if="agentVersion && latestAgentVersion && !isUpToDate"
                class="badge bg-warning-lt text-warning"
              >
                {{ t('host.capabilitiesUpdateAvailable', { version: latestAgentVersion }) }}
              </span>
            </div>
            <button
              v-if="canUpdateAgent"
              type="button"
              class="btn btn-sm btn-primary"
              :disabled="agentUpdateLoading"
              data-test="capabilities-update-agent"
              @click="$emit('update-agent')"
            >
              <span
                v-if="agentUpdateLoading"
                class="spinner-border spinner-border-sm me-1"
              />
              {{ t('host.capabilitiesUpdateAgentButton') }}
            </button>
          </div>
        </div>

        <div
          v-if="hasOptionToEnable"
          class="border-top mt-3 pt-3 small text-secondary"
          data-test="capabilities-how-to"
        >
          <div>{{ t('host.capabilitiesConfigHowTo') }}</div>
          <div class="d-flex align-items-center gap-1 mt-1">
            <code>{{ RESTART_COMMAND }}</code>
            <CopyButton
              :text="RESTART_COMMAND"
              data-test="capabilities-copy-restart"
            />
          </div>
        </div>
      </div>
    </div>

    <!-- Categorized capability matrix -->
    <div
      v-for="group in groupedCapabilities"
      :key="group.category"
      class="card mb-3"
    >
      <div class="card-header">
        <h3 class="card-title mb-0">
          {{ t(group.titleKey) }}
        </h3>
      </div>
      <div class="table-responsive">
        <table class="table table-vcenter card-table capability-table">
          <thead>
            <tr>
              <th scope="col">
                {{ t('host.capabilitiesColCapability') }}
              </th>
              <th scope="col">
                {{ t('host.capabilitiesColStatus') }}
              </th>
              <th scope="col">
                {{ t('host.capabilitiesColDetails') }}
              </th>
              <th
                scope="col"
                class="text-end"
              >
                <span class="visually-hidden">{{ t('host.capabilitiesColActions') }}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in group.items"
              :key="item.key"
              :data-test="`capability-${item.key}`"
            >
              <td style="width: 34%;">
                <div class="fw-medium">
                  {{ t(item.labelKey) }}
                </div>
                <div class="text-secondary small">
                  {{ t(item.descriptionKey) }}
                </div>
              </td>
              <td
                class="text-nowrap"
                style="width: 18%;"
              >
                <span
                  class="badge"
                  :class="statusBadgeClass(item.status)"
                  :data-test="`capability-status-${item.key}`"
                >
                  {{ t(statusLabelKey(item.status)) }}
                </span>
              </td>
              <td class="capability-details">
                <template v-if="item.diagnostics.length">
                  <div
                    v-for="(diag, idx) in item.diagnostics"
                    :key="idx"
                    class="small"
                    :class="diagnosticClass[diag.severity] ?? 'text-secondary'"
                  >
                    {{ diag.message }}
                  </div>
                </template>
                <template v-else-if="item.status === 'unavailable'">
                  <div class="small text-secondary">
                    <span
                      v-if="item.minVersion"
                      class="fw-medium me-1"
                    >{{ t('host.capabilitiesRequiresVersion', { version: item.minVersion }) }}.</span>
                    {{ t('host.capabilitiesUpdateRequiredHint') }}
                  </div>
                </template>
                <template v-else-if="item.status === 'disabled' && (item.configKey || item.hintKey)">
                  <div
                    v-if="item.configKey"
                    class="d-flex flex-wrap align-items-center gap-1 small text-secondary"
                  >
                    {{ t('host.capabilitiesConfigHint') }}
                    <!-- Kept together: the button must not wrap away from its line. -->
                    <span class="d-inline-flex align-items-center gap-1">
                      <code>{{ item.configKey }}: true</code>
                      <CopyButton
                        :text="`${item.configKey}: true`"
                        :data-test="`capability-copy-${item.key}`"
                      />
                    </span>
                  </div>
                  <div
                    v-if="item.hintKey"
                    class="small text-secondary"
                  >
                    {{ t(item.hintKey) }}
                  </div>
                </template>
                <template v-else-if="item.configKey">
                  <code class="small">{{ item.configKey }}: true</code>
                </template>
                <template v-else-if="item.configFile">
                  <code class="small">{{ item.configFile }}</code>
                </template>
                <template v-else-if="item.category !== 'modules'">
                  <span class="text-secondary small">{{ t('host.capabilitiesBuiltinLabel') }}</span>
                </template>
              </td>
              <td class="capability-actions text-end text-nowrap">
                <button
                  v-if="item.tabTarget && (isActiveStatus(item.status) || item.category === 'modules')"
                  type="button"
                  class="btn btn-sm"
                  :data-test="`capability-open-${item.key}`"
                  @click="$emit('go-tab', item.tabTarget)"
                >
                  {{ t('host.capabilitiesOpenTab') }}
                </button>
                <RouterLink
                  v-else-if="item.link && isActiveStatus(item.status) && can(item.link.action)"
                  class="btn btn-sm"
                  :data-test="`capability-link-${item.key}`"
                  :to="{ path: item.link.path, query: hostId ? { host_id: hostId } : {} }"
                >
                  {{ t('host.capabilitiesOpenScreen') }}
                </RouterLink>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import CopyButton from '../CopyButton.vue'
import { can } from '../../shared/auth'
import type { DiagnosticIssue, DiagnosticSeverity } from '../../types/host'
import {
  evaluateHostCapabilities,
  type CapabilityCategory,
  type CapabilityStatus,
  type HostCapabilityItem,
} from '../../utils/hostCapabilities'

const props = withDefaults(defineProps<{
  hostId?: string
  collectors?: Record<string, boolean> | null
  diagnostics?: DiagnosticIssue[] | null
  agentVersion?: string
  latestAgentVersion?: string
  isUpToDate?: boolean
  canUpdateAgent?: boolean
  agentUpdateLoading?: boolean
  /** What the modules use on this host, listed after the agent's collectors. */
  modules?: HostCapabilityItem[]
}>(), {
  hostId: '',
  collectors: undefined,
  diagnostics: undefined,
  agentVersion: '',
  latestAgentVersion: '',
  isUpToDate: false,
  canUpdateAgent: false,
  agentUpdateLoading: false,
  modules: () => [],
})

defineEmits<{
  'go-tab': [tab: string]
  'update-agent': []
}>()

const { t } = useI18n()

const CATEGORY_ORDER: { category: CapabilityCategory; titleKey: string }[] = [
  { category: 'system', titleKey: 'host.capabilitiesCategorySystem' },
  { category: 'services', titleKey: 'host.capabilitiesCategoryServices' },
  { category: 'maintenance', titleKey: 'host.capabilitiesCategoryMaintenance' },
  { category: 'network', titleKey: 'host.capabilitiesCategoryNetwork' },
  { category: 'discovery', titleKey: 'host.capabilitiesCategoryDiscovery' },
  { category: 'modules', titleKey: 'host.capabilitiesCategoryModules' },
]

const items = computed<HostCapabilityItem[]>(() => [
  ...evaluateHostCapabilities({
    collectors: props.collectors,
    diagnostics: props.diagnostics,
    agentVersion: props.agentVersion,
    isUpToDate: props.isUpToDate,
  }),
  ...props.modules,
])

const RESTART_COMMAND = 'systemctl restart serversupervisor-agent'

const hasOptionToEnable = computed(() => items.value.some((i) => i.status === 'disabled' && i.configKey))

const groupedCapabilities = computed(() =>
  CATEGORY_ORDER.map((group) => ({
    ...group,
    items: items.value.filter((i) => i.category === group.category),
  })).filter((g) => g.items.length > 0),
)

const enabledCount = computed(() =>
  items.value.filter((i) => i.status === 'enabled' || i.status === 'warning' || i.status === 'error').length,
)
const disabledCount = computed(() => items.value.filter((i) => i.status === 'disabled').length)
const unavailableCount = computed(() => items.value.filter((i) => i.status === 'unavailable').length)
const issuesCount = computed(() =>
  items.value.filter((i) => i.status === 'warning' || i.status === 'error').length,
)

function isActiveStatus(status: CapabilityStatus): boolean {
  return status === 'enabled' || status === 'warning' || status === 'error'
}

const diagnosticClass: Record<DiagnosticSeverity, string> = {
  error: 'text-danger',
  warning: 'text-warning',
  info: 'text-secondary',
}

function statusBadgeClass(status: CapabilityStatus): string {
  switch (status) {
    case 'enabled':
      return 'bg-success-lt text-success'
    case 'warning':
      return 'bg-warning-lt text-warning'
    case 'error':
      return 'bg-danger-lt text-danger'
    case 'unavailable':
      return 'bg-azure-lt text-azure'
    default:
      return 'bg-secondary-lt text-secondary'
  }
}

function statusLabelKey(status: CapabilityStatus): string {
  switch (status) {
    case 'enabled':
      return 'host.capabilitiesStatusEnabled'
    case 'warning':
      return 'host.capabilitiesStatusWarning'
    case 'error':
      return 'host.capabilitiesStatusError'
    case 'unavailable':
      return 'host.capabilitiesStatusUnavailable'
    default:
      return 'host.capabilitiesStatusDisabled'
  }
}
</script>

<style scoped>
/* Narrow screens: one block per capability, so the line to copy is never cut. */
@media (max-width: 767px) {
  .capability-table,
  .capability-table tbody {
    display: block;
  }

  .capability-table thead {
    display: none;
  }

  .capability-table tbody tr {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: start;
    gap: 0.5rem 0.75rem;
    padding: 0.75rem 1rem;
    border-bottom: var(--tblr-border-width) solid var(--tblr-border-color);
  }

  .capability-table tbody tr:last-child {
    border-bottom: 0;
  }

  .capability-table tbody td {
    display: block;
    width: auto !important;
    padding: 0 !important;
    border: 0;
    overflow-wrap: anywhere;
  }

  .capability-table tbody .capability-details,
  .capability-table tbody .capability-actions {
    grid-column: 1 / -1;
  }

  .capability-table tbody .capability-actions:empty {
    display: none;
  }
}
</style>
