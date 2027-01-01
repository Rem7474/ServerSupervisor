<template>
  <div class="card">
    <div class="card-header d-flex align-items-center justify-content-between">
      <h3 class="card-title">
        {{ resolvedTitle }}
      </h3>
      <button
        v-if="showRefresh"
        type="button"
        class="btn btn-sm btn-ghost-secondary"
        @click="$emit('refresh')"
      >
        <IconRefresh :size="14" />
        {{ t('proxmox.refreshButton') }}
      </button>
    </div>

    <div
      v-if="loading && !executions.length"
      class="card-body"
    >
      <LoadingSkeleton variant="table" />
    </div>
    <div
      v-else-if="executions.length === 0"
      class="card-body"
    >
      <EmptyState :title="resolvedEmptyText" />
    </div>
    <div
      v-else
      class="table-responsive"
    >
      <table
        class="table table-vcenter card-table table-sm table-mobile-md"
        role="table"
      >
        <thead>
          <tr v-if="kind === 'tracker'">
            <th>Date</th>
            <th>{{ t('webhooks.releaseColumn') }}</th>
            <th>{{ t('webhooks.hostColumn') }}</th>
            <th>{{ t('webhooks.statusColumn') }}</th>
            <th>{{ t('webhooks.logsColumn') }}</th>
          </tr>
          <tr v-else>
            <th>Date</th>
            <th>{{ t('webhooks.repoBranchColumn') }}</th>
            <th>{{ t('webhooks.commitColumn') }}</th>
            <th>{{ t('webhooks.statusColumn') }}</th>
            <th>{{ t('webhooks.logsColumn') }}</th>
          </tr>
        </thead>
        <tbody role="rowgroup">
          <tr
            v-for="execution in pagedExecutions"
            :key="execution.id || execution.sourceId"
            class="flex-row"
            role="row"
          >
            <template v-if="kind === 'tracker'">
              <td
                class="text-muted small text-nowrap d-none d-md-table-cell"
                role="cell"
              >
                <RelativeTime :date="execution.triggered_at || ''" />
              </td>
              <td
                class="small flex-fill overflow-hidden"
                role="cell"
              >
                <div class="d-flex align-items-start gap-2">
                  <div
                    class="me-auto"
                    :class="{ 'text-break': isPhone }"
                  >
                    <a
                      v-if="execution.release_url"
                      :href="execution.release_url"
                      target="_blank"
                      class="link-primary fw-semibold"
                    >{{ execution.tag_name || '—' }}</a>
                    <span
                      v-else
                      class="fw-semibold"
                    >{{ execution.tag_name || '—' }}</span>
                  </div>
                  <div
                    v-if="isPhone"
                    class="flex-shrink-0"
                  >
                    <span
                      class="badge"
                      :class="execStatusBadge(execution.status)"
                    >{{ commandStatusLabel(execution.status) }}</span>
                    <router-link
                      v-if="execution.alerts_after_count"
                      to="/alerts?tab=incidents"
                      class="badge bg-danger-lt text-danger ms-1 text-decoration-none"
                      :title="t('webhooks.alertsTriggeredTooltip', { n: execution.alerts_after_count }, Number(execution.alerts_after_count) || 0)"
                    >
                      ⚠ {{ execution.alerts_after_count }}
                    </router-link>
                  </div>
                </div>
                <div
                  v-if="execution.release_name && execution.release_name !== execution.tag_name"
                  class="text-muted text-break"
                >
                  {{ execution.release_name }}
                </div>
                <div
                  v-if="isPhone"
                  class="text-secondary text-truncate"
                >
                  <RelativeTime :date="execution.triggered_at || ''" /> · {{ execution.host_name || execution.host_id || '—' }}
                </div>
              </td>
              <td
                class="small text-muted d-none d-md-table-cell"
                role="cell"
              >
                {{ execution.host_name || execution.host_id || '—' }}
              </td>
              <td
                class="d-none d-md-table-cell"
                role="cell"
              >
                <span
                  class="badge"
                  :class="execStatusBadge(execution.status)"
                >{{ commandStatusLabel(execution.status) }}</span>
                <router-link
                  v-if="execution.alerts_after_count"
                  to="/alerts?tab=incidents"
                  class="badge bg-danger-lt text-danger ms-1 text-decoration-none"
                  :title="t('webhooks.alertsTriggeredTooltip', { n: execution.alerts_after_count }, Number(execution.alerts_after_count) || 0)"
                >
                  ⚠ {{ execution.alerts_after_count }}
                </router-link>
              </td>
            </template>
            <template v-else>
              <td
                class="text-muted small text-nowrap d-none d-md-table-cell"
                role="cell"
              >
                <RelativeTime :date="execution.triggered_at || ''" />
              </td>
              <td
                class="small flex-fill overflow-hidden"
                role="cell"
              >
                <div class="d-flex align-items-start gap-2">
                  <div
                    class="text-break me-auto"
                    :class="{ 'fw-semibold': isPhone }"
                  >
                    {{ execution.repo_name || execution.sourceName || '—' }}
                  </div>
                  <span
                    v-if="isPhone"
                    class="badge flex-shrink-0"
                    :class="execStatusBadge(execution.status)"
                  >{{ commandStatusLabel(execution.status) }}</span>
                </div>
                <div
                  class="text-muted"
                  :class="{ 'text-truncate': isPhone }"
                >
                  {{ execution.branch || '—' }}
                  <template v-if="isPhone && execution.commit_sha">
                    · <span class="font-monospace">{{ execution.commit_sha.slice(0, 7) }}</span>
                  </template>
                </div>
                <template v-if="isPhone">
                  <div class="text-truncate">
                    {{ execution.commit_message || '—' }}
                  </div>
                  <div class="text-secondary">
                    <RelativeTime :date="execution.triggered_at || ''" />
                  </div>
                </template>
              </td>
              <td
                class="td-truncate small d-none d-md-table-cell"
                role="cell"
              >
                <div
                  v-if="execution.commit_sha"
                  class="font-monospace text-muted"
                >
                  {{ execution.commit_sha.slice(0, 7) }}
                </div>
                <div
                  class="text-truncate"
                  :title="execution.commit_message"
                >
                  {{ execution.commit_message || '—' }}
                </div>
              </td>
              <td
                class="d-none d-md-table-cell"
                role="cell"
              >
                <span
                  class="badge"
                  :class="execStatusBadge(execution.status)"
                >{{ commandStatusLabel(execution.status) }}</span>
              </td>
            </template>
            <td
              :class="hasActions(execution) ? '' : 'd-none d-md-table-cell'"
              role="cell"
            >
              <RowActions
                v-if="isPhone"
                :actions="rowActions(execution)"
                :name="execution.tag_name || execution.repo_name || execution.sourceName || ''"
              />
              <div
                v-else
                class="btn-list justify-content-md-end flex-wrap flex-md-nowrap"
              >
                <button
                  v-if="execution.command_id && logsMode === 'inline'"
                  type="button"
                  class="btn btn-icon btn-sm btn-ghost-secondary"
                  :title="t('proxmox.viewLogsTooltip')"
                  :aria-label="t('proxmox.viewLogsTooltip')"
                  @click="$emit('open-logs', execution.command_id)"
                >
                  <IconFileText :size="14" />
                </button>
                <router-link
                  v-else-if="execution.command_id"
                  :to="`/audit?command=${execution.command_id}`"
                  class="btn btn-icon btn-sm btn-ghost-secondary"
                  :title="t('proxmox.viewLogsTooltip')"
                  :aria-label="t('proxmox.viewLogsTooltip')"
                >
                  <IconFileText :size="14" />
                </router-link>
                <span
                  v-else
                  class="text-muted"
                >—</span>
                <button
                  v-if="kind !== 'tracker' && execution.raw_payload"
                  type="button"
                  class="btn btn-icon btn-sm btn-ghost-secondary"
                  :title="t('webhooks.viewReceivedPayloadTooltip')"
                  :aria-label="t('webhooks.viewReceivedPayloadTooltip')"
                  @click="$emit('open-payload', execution.raw_payload)"
                >
                  <IconBraces :size="14" />
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div
      v-if="totalPages > 1"
      class="card-footer d-flex align-items-center justify-content-between"
    >
      <div class="text-secondary small">
        {{ t('webhooks.paginationRangeLabel', { from: (currentPage - 1) * PAGE_SIZE + 1, to: Math.min(currentPage * PAGE_SIZE, props.executions.length), total: props.executions.length }) }}
      </div>
      <PaginationNav
        :current-page="currentPage"
        :total-pages="totalPages"
        @select="setPage"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'
import { useI18n } from 'vue-i18n'
import { IconBraces, IconFileText, IconRefresh } from '@tabler/icons-vue'
import RelativeTime from '../RelativeTime.vue'
import PaginationNav from '../PaginationNav.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import EmptyState from '../EmptyState.vue'
import { usePagination } from '../../composables/usePagination'
import { commandStatusLabel } from '../../utils/commandStatus'
import { execBadgeColor } from '../../utils/statusClasses'

interface Execution {
  id?: string | number
  sourceId?: string | number
  sourceName?: string
  triggered_at?: string
  tag_name?: string
  release_url?: string
  release_name?: string
  host_id?: string
  host_name?: string
  repo_name?: string
  branch?: string
  commit_sha?: string
  commit_message?: string
  command_id?: string
  status?: string
  alerts_after_count?: number
  raw_payload?: string
}

const { t } = useI18n()

const props = withDefaults(defineProps<{
  executions?: Execution[]
  loading?: boolean
  kind?: string
  title?: string
  emptyText?: string
  showRefresh?: boolean
  logsMode?: string
}>(), {
  executions: () => [],
  loading: false,
  kind: 'webhook',
  title: undefined,
  emptyText: undefined,
  showRefresh: false,
  logsMode: 'link',
})

const resolvedTitle = computed(() => props.title ?? t('webhooks.executionHistoryTitle'))
const resolvedEmptyText = computed(() => props.emptyText ?? t('webhooks.noExecutionRecordedTitle'))

const PAGE_SIZE = 20

const allExecutions = computed(() => props.executions)

const {
  currentPage,
  totalPages,
  pagedItems: pagedExecutions,
  setPage,
} = usePagination({ items: allExecutions, pageSize: PAGE_SIZE })

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'open-logs', commandId: string): void
  (e: 'open-payload', rawPayload: string): void
}>()

const router = useRouter()
const isPhone = useMediaQuery('(max-width: 767.98px)')

function rowActions(execution: Execution): RowAction[] {
  const actions: RowAction[] = []
  const commandId = execution.command_id
  if (commandId) {
    actions.push({
      key: 'logs',
      label: t('proxmox.viewLogsTooltip'),
      icon: IconFileText,
      run: () => {
        if (props.logsMode === 'inline') emit('open-logs', commandId)
        else void router.push(`/audit?command=${commandId}`)
      },
    })
  }
  const payload = execution.raw_payload
  if (props.kind !== 'tracker' && payload) {
    actions.push({ key: 'payload', label: t('webhooks.viewReceivedPayloadTooltip'), icon: IconBraces, run: () => emit('open-payload', payload) })
  }
  return actions
}

function hasActions(execution: Execution): boolean {
  return !!execution.command_id || (props.kind !== 'tracker' && !!execution.raw_payload)
}

function execStatusBadge(status: string | undefined): string {
  return execBadgeColor(status)
}
</script>
