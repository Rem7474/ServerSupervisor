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
        class="table table-vcenter card-table table-sm table-cards"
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
            role="row"
          >
            <template v-if="kind === 'tracker'">
              <td
                class="text-muted small text-nowrap"
                role="cell"
              >
                <RelativeTime :date="execution.triggered_at || ''" />
              </td>
              <td
                class="small tc-title"
                role="cell"
              >
                <div>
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
                  v-if="execution.release_name && execution.release_name !== execution.tag_name"
                  class="text-muted execution-release"
                >
                  {{ execution.release_name }}
                </div>
              </td>
              <td
                class="small text-muted"
                role="cell"
              >
                {{ execution.host_name || execution.host_id || '—' }}
              </td>
              <td
                class="tc-status"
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
                class="text-muted small text-nowrap"
                role="cell"
              >
                <RelativeTime :date="execution.triggered_at || ''" />
              </td>
              <td
                class="small"
                role="cell"
              >
                <div
                  class="execution-repo"
                  :title="execution.repo_name"
                >
                  {{ execution.repo_name || execution.sourceName || '—' }}
                </div>
                <div class="text-muted">
                  {{ execution.branch || '—' }}
                </div>
              </td>
              <td
                class="small tc-title"
                role="cell"
              >
                <div
                  v-if="execution.commit_sha"
                  class="font-monospace text-muted"
                >
                  {{ execution.commit_sha.slice(0, 7) }}
                </div>
                <div
                  class="execution-commit"
                  :title="execution.commit_message"
                >
                  {{ execution.commit_message || '—' }}
                </div>
              </td>
              <td
                class="tc-status"
                role="cell"
              >
                <span
                  class="badge"
                  :class="execStatusBadge(execution.status)"
                >{{ commandStatusLabel(execution.status) }}</span>
              </td>
            </template>
            <td
              :class="hasActions(execution) ? 'tc-actions' : 'tc-hide'"
              role="cell"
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
                <span class="d-md-none ms-1">{{ t('webhooks.logsColumn') }}</span>
              </button>
              <router-link
                v-else-if="execution.command_id"
                :to="`/audit?command=${execution.command_id}`"
                class="btn btn-icon btn-sm btn-ghost-secondary"
                :title="t('proxmox.viewLogsTooltip')"
                :aria-label="t('proxmox.viewLogsTooltip')"
              >
                <IconFileText :size="14" />
                <span class="d-md-none ms-1">{{ t('webhooks.logsColumn') }}</span>
              </router-link>
              <span
                v-else
                class="text-muted d-none d-md-inline"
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
                <span class="d-md-none ms-1">{{ t('webhooks.payloadButton') }}</span>
              </button>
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

defineEmits<{
  (e: 'refresh'): void
  (e: 'open-logs', commandId: string): void
  (e: 'open-payload', rawPayload: string): void
}>()

function hasActions(execution: Execution): boolean {
  return !!execution.command_id || (props.kind !== 'tracker' && !!execution.raw_payload)
}

function execStatusBadge(status: string | undefined): string {
  return execBadgeColor(status)
}
</script>

<style scoped>
@media (min-width: 768px) {
  .execution-repo,
  .execution-commit,
  .execution-release {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .execution-repo {
    max-width: 160px;
  }

  .execution-commit {
    max-width: 140px;
  }

  .execution-release {
    max-width: 180px;
  }
}

@media (max-width: 767.98px) {
  td.tc-actions .btn {
    padding-inline: 0.75rem;
  }
}
</style>
