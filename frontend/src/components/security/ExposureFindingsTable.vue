<template>
  <div>
    <EmptyState
      v-if="!findings.length"
      data-test="no-findings"
      :title="t('exposure.noFindings')"
    />
    <div
      v-else
      class="table-responsive"
    >
      <table
        class="table table-vcenter card-table table-mobile-md"
        role="table"
      >
        <thead>
          <tr>
            <th>{{ t('exposure.colSeverity') }}</th>
            <th v-if="showHost">
              {{ t('exposure.colHost') }}
            </th>
            <th>{{ t('exposure.colFinding') }}</th>
            <th>{{ t('exposure.colSince') }}</th>
            <th class="w-1" />
          </tr>
        </thead>
        <tbody role="rowgroup">
          <template
            v-for="f in pagedFindings"
            :key="f.id"
          >
            <tr
              class="flex-row"
              :data-test="`finding-${f.id}`"
              role="row"
            >
              <td
                class="d-none d-md-table-cell"
                role="cell"
              >
                <span
                  class="badge"
                  :class="severityBadgeClass(f.severity)"
                >{{ t(`exposure.severity.${f.severity}`) }}</span>
              </td>
              <td
                v-if="showHost"
                class="d-none d-md-table-cell"
                role="cell"
              >
                <router-link :to="`/hosts/${f.host_id}`">
                  {{ f.host_name || f.host_id }}
                </router-link>
              </td>
              <td
                class="flex-fill overflow-hidden"
                :class="{ 'text-break': isPhone }"
                role="cell"
              >
                <div class="d-flex align-items-start gap-2">
                  <div class="fw-medium me-auto">
                    {{ ruleTitle(f.rule_key) }}
                  </div>
                  <span
                    class="d-md-none flex-shrink-0 badge"
                    :class="severityBadgeClass(f.severity)"
                  >{{ t(`exposure.severity.${f.severity}`) }}</span>
                </div>
                <div class="text-secondary small">
                  {{ evidenceSummary(f) || f.subject }}
                </div>
                <div
                  v-if="firewallVerdict(f)"
                  class="small mt-1"
                  data-test="pve-firewall"
                >
                  <span
                    class="badge"
                    :class="firewallVerdict(f) === 'denied' ? 'bg-success-lt text-success' : 'bg-warning-lt text-warning'"
                  >{{ t(`exposure.pveFirewall.${firewallVerdict(f)}`) }}</span>
                </div>
                <div
                  v-if="f.acknowledged_at"
                  class="small mt-1"
                  data-test="ack-info"
                >
                  <span class="badge bg-success-lt text-success me-1">{{ t('exposure.acknowledged') }}</span>
                  <span class="text-secondary">{{ f.acknowledged_by }} — {{ f.ack_reason }}</span>
                </div>
                <div class="d-md-none small text-secondary mt-1">
                  <template v-if="showHost">
                    <router-link :to="`/hosts/${f.host_id}`">
                      {{ f.host_name || f.host_id }}
                    </router-link>
                    ·
                  </template>
                  {{ formatDate(f.first_seen) }}
                  <span
                    v-if="f.resolved_at"
                    class="badge bg-secondary-lt text-secondary ms-1"
                  >{{ t('exposure.resolved') }}</span>
                </div>
              </td>
              <td
                class="text-secondary small text-nowrap d-none d-md-table-cell"
                role="cell"
              >
                {{ formatDate(f.first_seen) }}
                <span
                  v-if="f.resolved_at"
                  class="badge bg-secondary-lt text-secondary ms-1"
                >{{ t('exposure.resolved') }}</span>
              </td>
              <td
                class="text-md-end text-nowrap"
                :class="f.rule_key === 'new_listener' || (canAck && !f.resolved_at) ? '' : 'd-none d-md-table-cell'"
                role="cell"
              >
                <RowActions
                  v-if="isPhone"
                  :actions="phoneActions(f)"
                  :name="`${ruleTitle(f.rule_key)} ${f.subject}`"
                />
                <div
                  v-else
                  class="btn-list justify-content-md-end flex-wrap flex-md-nowrap"
                >
                  <router-link
                    v-if="f.rule_key === 'new_listener'"
                    :to="logsRoute(f)"
                    class="btn btn-sm btn-ghost-secondary"
                    data-test="finding-logs"
                  >
                    {{ t('exposure.viewLogs') }}
                  </router-link>
                  <template v-if="canAck && !f.resolved_at">
                    <button
                      v-if="f.acknowledged_at"
                      type="button"
                      class="btn btn-sm"
                      :disabled="busy"
                      data-test="unack"
                      @click="emit('unack', f.id)"
                    >
                      {{ t('exposure.unacknowledge') }}
                    </button>
                    <button
                      v-else
                      type="button"
                      class="btn btn-sm"
                      :disabled="busy"
                      data-test="ack-open"
                      @click="startAck(f.id)"
                    >
                      {{ t('exposure.acknowledge') }}
                    </button>
                  </template>
                </div>
              </td>
            </tr>
            <tr
              v-if="ackingId === f.id"
              :data-test="`ack-form-${f.id}`"
            >
              <td
                :colspan="showHost ? 5 : 4"
                role="cell"
              >
                <form
                  class="d-flex flex-column flex-md-row gap-2 align-items-stretch align-items-md-center"
                  @submit.prevent="submitAck(f.id)"
                >
                  <input
                    v-model="reason"
                    type="text"
                    class="form-control form-control-sm"
                    maxlength="500"
                    :placeholder="t('exposure.reasonPlaceholder')"
                    :aria-label="t('exposure.reasonPlaceholder')"
                    data-test="ack-reason"
                  >
                  <button
                    type="submit"
                    class="btn btn-sm btn-primary"
                    :disabled="busy || !reason.trim()"
                    data-test="ack-confirm"
                  >
                    {{ t('exposure.confirmAck') }}
                  </button>
                  <button
                    type="button"
                    class="btn btn-sm"
                    @click="ackingId = null"
                  >
                    {{ t('common.cancel') }}
                  </button>
                </form>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
    <ListFooter
      v-bind="footer"
      @select="setPage"
      @more="nextPage"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { IconArrowBackUp, IconCheck, IconList } from '@tabler/icons-vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'
import ListFooter from '../../shared/ui/ListFooter.vue'
import { usePagination } from '../../composables/usePagination'
import EmptyState from '../EmptyState.vue'
import type { ExposureFinding } from '../../types/generated'
import { aroundInstant, logsLink } from '../../utils/logs'
import { evidenceSummary, severityBadgeClass } from '../../utils/exposure'

const props = defineProps<{
  findings: ExposureFinding[]
  showHost?: boolean
  canAck?: boolean
  busy?: boolean
  /** Changes with the filters of the caller: the list goes back to its start. */
  resetKey?: string
}>()

const emit = defineEmits<{
  (e: 'ack', id: number, reason: string): void
  (e: 'unack', id: number): void
}>()

const { t, te } = useI18n()
const router = useRouter()
const isPhone = useMediaQuery('(max-width: 767.98px)')
const ackingId = ref<number | null>(null)
const reason = ref('')

const { pagedItems: pagedFindings, footer, setPage, nextPage } = usePagination({
  items: computed(() => props.findings),
  pageSize: 25,
  allFromTablet: true,
  resetOn: [() => props.resetKey],
})

/** Logs of the host around the moment the port first showed up. */
function logsRoute(f: ExposureFinding) {
  return logsLink({ hostId: f.host_id, ...aroundInstant(f.first_seen) })
}

function phoneActions(f: ExposureFinding): RowAction[] {
  const actions: RowAction[] = []
  if (f.rule_key === 'new_listener') {
    actions.push({ key: 'logs', label: t('exposure.viewLogs'), icon: IconList, test: 'finding-logs', run: () => { void router.push(logsRoute(f)) } })
  }
  if (props.canAck && !f.resolved_at) {
    actions.push(f.acknowledged_at
      ? { key: 'unack', label: t('exposure.unacknowledge'), icon: IconArrowBackUp, disabled: props.busy, test: 'unack', run: () => emit('unack', f.id) }
      : { key: 'ack', label: t('exposure.acknowledge'), icon: IconCheck, disabled: props.busy, test: 'ack-open', run: () => startAck(f.id) })
  }
  return actions
}

function startAck(id: number): void {
  ackingId.value = id
  reason.value = ''
}

function submitAck(id: number): void {
  const r = reason.value.trim()
  if (!r) return
  emit('ack', id, r)
  ackingId.value = null
}

/** What the guest's Proxmox firewall does to the listener, when it is known. */
function firewallVerdict(f: ExposureFinding): 'denied' | 'allowed' | '' {
  const v = (f.evidence as Record<string, unknown> | null)?.pve_firewall
  return v === 'denied' || v === 'allowed' ? v : ''
}

function ruleTitle(key: string): string {
  return te(`exposure.rules.${key}`) ? t(`exposure.rules.${key}`) : key
}

function formatDate(iso: string): string {
  return new Date(iso).toLocaleString()
}
</script>
