<template>
  <div>
    <div class="page-header d-print-none mb-4">
      <div class="row g-2 align-items-center">
        <div class="col">
          <div class="page-pretitle">
            <router-link
              to="/network"
              class="text-decoration-none"
            >
              {{ t('netpolicy.breadcrumb') }}
            </router-link>
          </div>
          <h1 class="page-title">
            {{ t('netpolicy.title') }}
          </h1>
          <div class="text-muted small mt-1">
            {{ t('netpolicy.subtitle') }}
          </div>
        </div>
      </div>
    </div>

    <div
      v-if="error"
      class="alert alert-danger mb-3"
      role="alert"
    >
      {{ error }}
    </div>

    <div
      v-if="loading && !fetched"
      class="card"
    >
      <div class="card-body">
        <LoadingSkeleton
          variant="table"
          :lines="5"
        />
      </div>
    </div>

    <template v-else>
      <div
        v-if="pendingFlows.length"
        class="alert alert-warning d-flex align-items-center gap-2"
        role="status"
        data-test="pending-banner"
      >
        <IconAlertTriangle :size="18" />
        <span class="flex-fill">{{ t('netpolicy.pendingBanner', { count: pendingFlows.length }, pendingFlows.length) }}</span>
        <button
          type="button"
          class="btn btn-sm"
          @click="tab = 'flows'"
        >
          {{ t('netpolicy.reviewPending') }}
        </button>
      </div>

      <ul class="nav nav-tabs mb-3">
        <li
          v-for="k in tabs"
          :key="k"
          class="nav-item"
        >
          <button
            type="button"
            class="nav-link"
            :class="{ active: tab === k }"
            :data-test="`tab-${k}`"
            @click="tab = k"
          >
            {{ t(`netpolicy.tabs.${k}`) }}
            <span
              v-if="k === 'compliance' && compliance && compliance.open > 0"
              class="badge bg-red-lt text-red ms-1"
            >{{ compliance.open }}</span>
          </button>
        </li>
      </ul>

      <!-- Zones -->
      <div
        v-if="tab === 'zones'"
        class="row row-cards"
      >
        <div
          v-for="z in zones"
          :key="z.id"
          class="col-md-6 col-xl-4"
        >
          <div
            class="card h-100"
            :data-test="`zone-${z.key}`"
          >
            <div
              class="card-status-top"
              :style="{ background: z.color }"
            />
            <div class="card-header">
              <h3 class="card-title">
                {{ z.label }}
              </h3>
              <div class="card-actions">
                <span
                  v-if="z.npm_allowed"
                  class="badge bg-green-lt text-green"
                  :title="t('netpolicy.npmAllowedHint')"
                >{{ t('netpolicy.npmAllowed') }}</span>
              </div>
            </div>
            <div class="card-body">
              <div class="text-secondary small mb-2">
                {{ z.description }}
              </div>
              <div
                v-if="!z.members.length"
                class="text-secondary small"
              >
                {{ t('netpolicy.noMembers') }}
              </div>
              <ul class="list-unstyled mb-0">
                <li
                  v-for="m in z.members"
                  :key="m.id"
                  class="d-flex align-items-center gap-2 py-1"
                >
                  <span class="badge bg-secondary-lt">{{ t(`netpolicy.kinds.${m.kind}`) }}</span>
                  <span class="flex-fill text-break">{{ endpointLabel(m.kind, m.ref) }}</span>
                  <button
                    v-if="isAdmin"
                    type="button"
                    class="btn btn-icon btn-sm btn-ghost-danger"
                    :title="t('netpolicy.removeMember')"
                    :aria-label="t('netpolicy.removeMember')"
                    :disabled="busy"
                    @click="removeMember(z.key, m.id)"
                  >
                    <IconTrash :size="14" />
                  </button>
                </li>
              </ul>
            </div>
            <div
              v-if="isAdmin"
              class="card-footer"
            >
              <form
                class="input-group input-group-sm"
                @submit.prevent="submitMember(z.key)"
              >
                <select
                  v-model="memberDraft(z.key).kind"
                  class="form-select flex-grow-0 w-auto"
                  :aria-label="t('netpolicy.memberKind')"
                >
                  <option value="cidr">
                    {{ t('netpolicy.kinds.cidr') }}
                  </option>
                  <option value="ip">
                    {{ t('netpolicy.kinds.ip') }}
                  </option>
                  <option value="host">
                    {{ t('netpolicy.kinds.host') }}
                  </option>
                </select>
                <select
                  v-if="memberDraft(z.key).kind === 'host'"
                  v-model="memberDraft(z.key).ref"
                  class="form-select"
                  :aria-label="t('netpolicy.memberRef')"
                >
                  <option
                    value=""
                    disabled
                  >
                    {{ t('netpolicy.pickHost') }}
                  </option>
                  <option
                    v-for="h in hosts"
                    :key="h.id"
                    :value="h.id"
                  >
                    {{ h.name }}
                  </option>
                </select>
                <input
                  v-else
                  v-model="memberDraft(z.key).ref"
                  class="form-control"
                  :placeholder="memberDraft(z.key).kind === 'cidr' ? '192.168.1.0/24' : '192.168.1.20'"
                  :aria-label="t('netpolicy.memberRef')"
                  autocapitalize="none"
                  autocorrect="off"
                  spellcheck="false"
                  inputmode="url"
                >
                <button
                  type="submit"
                  class="btn btn-primary"
                  :disabled="busy || !memberDraft(z.key).ref"
                >
                  {{ t('netpolicy.add') }}
                </button>
              </form>
            </div>
          </div>
        </div>
      </div>

      <!-- Flows -->
      <div
        v-if="tab === 'flows'"
        class="card"
      >
        <div class="card-header flex-wrap gap-2">
          <h3 class="card-title">
            {{ t('netpolicy.flowsTitle') }}
          </h3>
          <div
            v-if="isAdmin"
            class="card-actions d-flex flex-wrap gap-2"
          >
            <button
              type="button"
              class="btn btn-sm"
              :disabled="busy"
              data-test="sync-npm"
              @click="syncNPM"
            >
              <IconRefresh
                :size="14"
                class="icon me-1"
              />
              {{ t('netpolicy.syncNpm') }}
            </button>
            <button
              type="button"
              class="btn btn-primary btn-sm"
              @click="showFlowForm = !showFlowForm"
            >
              <IconPlus
                :size="14"
                class="icon me-1"
              />
              {{ t('netpolicy.newFlow') }}
            </button>
          </div>
        </div>
        <div
          v-if="lastNPMSync"
          class="card-body border-bottom py-2 small text-secondary"
          data-test="npm-status"
        >
          {{ t('netpolicy.npmStatus', { at: formatDateTimeSeconds(lastNPMSync.at), created: lastNPMSync.created, pending: lastNPMSync.pending, removed: lastNPMSync.removed }) }}
          <span v-if="lastNPMSync.unresolved?.length">
            · {{ t('netpolicy.npmUnresolved', { domains: lastNPMSync.unresolved.join(', ') }) }}
          </span>
        </div>
        <form
          v-if="showFlowForm && isAdmin"
          class="card-body border-bottom"
          data-test="flow-form"
          @submit.prevent="submitFlow"
        >
          <div class="row g-2">
            <div class="col-md-3">
              <label
                class="form-label"
                :for="`${uid}-src`"
              >{{ t('netpolicy.source') }}</label>
              <select
                :id="`${uid}-src`"
                v-model="flowDraft.src"
                class="form-select"
              >
                <option
                  v-for="z in zones"
                  :key="z.key"
                  :value="z.key"
                >
                  {{ z.label }}
                </option>
              </select>
            </div>
            <div class="col-md-3">
              <label
                class="form-label"
                :for="`${uid}-dst`"
              >{{ t('netpolicy.destination') }}</label>
              <select
                :id="`${uid}-dst`"
                v-model="flowDraft.dst"
                class="form-select"
              >
                <option
                  v-for="z in zones"
                  :key="z.key"
                  :value="z.key"
                >
                  {{ z.label }}
                </option>
              </select>
            </div>
            <div class="col-md-2">
              <label
                class="form-label"
                :for="`${uid}-proto`"
              >{{ t('netpolicy.proto') }}</label>
              <select
                :id="`${uid}-proto`"
                v-model="flowDraft.proto"
                class="form-select"
              >
                <option value="tcp">
                  tcp
                </option>
                <option value="udp">
                  udp
                </option>
                <option value="icmp">
                  icmp
                </option>
                <option value="any">
                  any
                </option>
              </select>
            </div>
            <div class="col-md-4">
              <label
                class="form-label"
                :for="`${uid}-ports`"
              >{{ t('netpolicy.ports') }}</label>
              <input
                :id="`${uid}-ports`"
                v-model="flowDraft.ports"
                class="form-control"
                placeholder="80,443,8000:8100"
              >
            </div>
            <div class="col-12">
              <label
                class="form-label"
                :for="`${uid}-reason`"
              >{{ t('netpolicy.reason') }}</label>
              <input
                :id="`${uid}-reason`"
                v-model="flowDraft.reason"
                class="form-control"
                :placeholder="t('netpolicy.reasonHint')"
                required
              >
            </div>
          </div>
          <div class="mt-3 d-flex gap-2">
            <button
              type="submit"
              class="btn btn-primary btn-sm"
              :disabled="busy || !flowDraft.reason.trim()"
            >
              {{ t('netpolicy.create') }}
            </button>
            <button
              type="button"
              class="btn btn-sm"
              @click="showFlowForm = false"
            >
              {{ t('netpolicy.cancel') }}
            </button>
          </div>
        </form>
        <div
          v-if="!flows.length"
          class="card-body"
        >
          <EmptyState
            :title="t('netpolicy.noFlows')"
            :subtitle="t('netpolicy.noFlowsHint')"
          />
        </div>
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
                <th>{{ t('netpolicy.source') }}</th>
                <th>{{ t('netpolicy.destination') }}</th>
                <th>{{ t('netpolicy.service') }}</th>
                <th>{{ t('netpolicy.reason') }}</th>
                <th>{{ t('netpolicy.origin') }}</th>
                <th>{{ t('netpolicy.status') }}</th>
                <th class="w-1" />
              </tr>
            </thead>
            <tbody role="rowgroup">
              <tr
                v-for="f in flows"
                :key="f.id"
                class="flex-row"
                :data-test="`flow-${f.id}`"
                role="row"
              >
                <td
                  class="flex-fill overflow-hidden"
                  role="cell"
                >
                  <div v-if="!isPhone">
                    <template v-if="f.src_kind === 'ip' && ipOwner(f.src_ref)">
                      {{ f.src_ref }} ·
                      <router-link
                        :to="ipOwner(f.src_ref)!.to"
                        :title="ipOwnerTitle(ipOwner(f.src_ref)!.source)"
                      >
                        {{ ipOwner(f.src_ref)!.name }}
                      </router-link>
                    </template>
                    <template v-else>
                      {{ endpointLabel(f.src_kind, f.src_ref) }}
                    </template>
                  </div>
                  <template v-else>
                    <div class="fw-medium text-break">
                      <template
                        v-for="(end, index) in endpoints(f)"
                        :key="index"
                      >
                        <span v-if="index"> → </span>
                        <template v-if="end.kind === 'ip' && ipOwner(end.ref)">
                          {{ end.ref }} ·
                          <router-link
                            :to="ipOwner(end.ref)!.to"
                            :title="ipOwnerTitle(ipOwner(end.ref)!.source)"
                          >
                            {{ ipOwner(end.ref)!.name }}
                          </router-link>
                        </template>
                        <template v-else>
                          {{ endpointLabel(end.kind, end.ref) }}
                        </template>
                      </template>
                    </div>
                    <div class="small d-flex flex-wrap align-items-center gap-2">
                      <span
                        class="badge"
                        :class="flowStatusClass(f)"
                      >{{ flowStatusLabel(f) }}</span>
                      <span class="text-secondary text-break">{{ f.proto }}<span v-if="f.ports">/{{ f.ports }}</span></span>
                    </div>
                    <div class="small text-secondary text-break">
                      {{ f.reason }}
                    </div>
                  </template>
                </td>
                <td
                  class="d-none d-md-table-cell"
                  role="cell"
                >
                  <template v-if="f.dst_kind === 'ip' && ipOwner(f.dst_ref)">
                    {{ f.dst_ref }} ·
                    <router-link
                      :to="ipOwner(f.dst_ref)!.to"
                      :title="ipOwnerTitle(ipOwner(f.dst_ref)!.source)"
                    >
                      {{ ipOwner(f.dst_ref)!.name }}
                    </router-link>
                  </template>
                  <template v-else>
                    {{ endpointLabel(f.dst_kind, f.dst_ref) }}
                  </template>
                </td>
                <td
                  class="text-nowrap d-none d-md-table-cell"
                  role="cell"
                >
                  {{ f.proto }}<span v-if="f.ports">/{{ f.ports }}</span>
                </td>
                <td
                  class="text-break d-none d-md-table-cell"
                  role="cell"
                >
                  {{ f.reason }}
                </td>
                <td
                  class="d-none d-md-table-cell"
                  role="cell"
                >
                  <span class="badge bg-secondary-lt">{{ t(`netpolicy.origins.${f.origin}`) }}</span>
                </td>
                <td
                  class="d-none d-md-table-cell"
                  role="cell"
                >
                  <span
                    class="badge"
                    :class="flowStatusClass(f)"
                  >{{ flowStatusLabel(f) }}</span>
                </td>
                <td
                  class="text-nowrap"
                  :class="isAdmin ? '' : 'd-none d-md-table-cell'"
                  role="cell"
                >
                  <RowActions
                    v-if="isPhone && isAdmin"
                    :actions="flowActions(f)"
                    :name="`${endpointLabel(f.src_kind, f.src_ref)} → ${endpointLabel(f.dst_kind, f.dst_ref)}`"
                  />
                  <div
                    v-else
                    class="btn-list justify-content-md-end flex-wrap flex-md-nowrap"
                  >
                    <template v-if="isAdmin">
                      <button
                        v-if="f.status === 'pending'"
                        type="button"
                        class="btn btn-sm btn-primary"
                        :disabled="busy"
                        @click="approveFlow(f.id)"
                      >
                        {{ t('netpolicy.approve') }}
                      </button>
                      <button
                        type="button"
                        class="btn btn-icon btn-sm btn-ghost-danger"
                        :title="t('netpolicy.deleteFlow')"
                        :aria-label="t('netpolicy.deleteFlow')"
                        :disabled="busy"
                        @click="removeFlow(f.id)"
                      >
                        <IconTrash :size="14" />
                      </button>
                    </template>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- Compliance -->
      <div
        v-if="tab === 'compliance'"
        class="card"
      >
        <div
          v-if="compliance && !compliance.configured"
          class="card-body"
        >
          <EmptyState
            :title="t('netpolicy.notConfigured')"
            :subtitle="t('netpolicy.notConfiguredHint')"
          />
        </div>
        <div
          v-else-if="!compliance || !compliance.findings.length"
          class="card-body"
        >
          <EmptyState
            :title="t('netpolicy.allClear')"
            :subtitle="t('netpolicy.allClearHint')"
          />
        </div>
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
                <th>{{ t('netpolicy.severity') }}</th>
                <th>{{ t('netpolicy.finding') }}</th>
                <th>{{ t('netpolicy.host') }}</th>
                <th class="w-1" />
              </tr>
            </thead>
            <tbody>
              <template
                v-for="f in compliance.findings"
                :key="f.code + f.subject"
              >
                <tr
                  class="flex-row flex-wrap"
                  :class="{ 'text-secondary': f.ack }"
                  :data-test="`finding-${f.subject}`"
                  role="row"
                >
                  <td
                    class="col-4 col-md-auto order-1 text-end text-md-start"
                    role="cell"
                  >
                    <span
                      class="badge"
                      :class="severityClass(f.severity)"
                    >{{ t(`netpolicy.severities.${f.severity}`) }}</span>
                  </td>
                  <td
                    class="col-8 col-md-auto order-first"
                    role="cell"
                  >
                    {{ describeFinding(f) }}
                    <div
                      v-if="f.ack"
                      class="small"
                    >
                      {{ t('netpolicy.ackedBy', { by: f.ack.acked_by, reason: f.ack.reason }) }}
                    </div>
                  </td>
                  <td
                    class="flex-fill order-2"
                    role="cell"
                  >
                    {{ f.host_name }}<span
                      v-if="f.zone"
                      class="text-secondary"
                    > · {{ endpointLabel('zone', f.zone) }}</span>
                  </td>
                  <td
                    class="text-nowrap flex-fill order-2"
                    :class="isAdmin ? '' : 'd-none d-md-table-cell'"
                    role="cell"
                  >
                    <div class="btn-list justify-content-md-end flex-wrap flex-md-nowrap">
                      <template v-if="isAdmin">
                        <button
                          v-if="f.ack"
                          type="button"
                          class="btn btn-sm"
                          :disabled="busy"
                          @click="unackFinding(f)"
                        >
                          {{ t('netpolicy.unack') }}
                        </button>
                        <button
                          v-else
                          type="button"
                          class="btn btn-sm"
                          @click="startAck(f)"
                        >
                          {{ t('netpolicy.ack') }}
                        </button>
                      </template>
                    </div>
                  </td>
                </tr>
                <tr v-if="ackTarget === f">
                  <td
                    colspan="4"
                    role="cell"
                  >
                    <form
                      class="input-group input-group-sm"
                      @submit.prevent="submitAck"
                    >
                      <input
                        v-model="ackReason"
                        class="form-control"
                        :placeholder="t('netpolicy.ackReasonHint')"
                        :aria-label="t('netpolicy.reason')"
                        required
                      >
                      <button
                        type="submit"
                        class="btn btn-primary"
                        :disabled="busy || !ackReason.trim()"
                      >
                        {{ t('netpolicy.ack') }}
                      </button>
                      <button
                        type="button"
                        class="btn"
                        @click="ackTarget = null"
                      >
                        {{ t('netpolicy.cancel') }}
                      </button>
                    </form>
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconAlertTriangle, IconCheck, IconPlus, IconRefresh, IconTrash } from '@tabler/icons-vue'
import EmptyState from '../components/EmptyState.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import RowActions, { type RowAction } from '../shared/ui/RowActions.vue'
import { useMediaQuery } from '../composables/useMediaQuery'
import { useNetworkPolicy, type PolicyTab } from '../composables/useNetworkPolicy'
import { useConfirmDialog } from '../composables/useConfirmDialog'
import { formatDateTimeSeconds } from '../utils/formatters'
import type { FindingSeverity, NetworkFlowRule, NetworkPolicyFinding } from '../types/netpolicy'
import { can } from '../shared/auth'

const { t } = useI18n()
const uid = useId()
const { confirm } = useConfirmDialog()
const isAdmin = can('network.policy')
const isPhone = useMediaQuery('(max-width: 767.98px)')

const {
  zones, flows, compliance, lastNPMSync, loading, fetched, error, busy, pendingFlows, hosts,
  load, addMember, removeMember, createFlow, approveFlow, deleteFlow, ackFinding, unackFinding, syncNPM,
  endpointLabel, ipOwner,
} = useNetworkPolicy()

const ipOwnerTitle = (source: 'host' | 'proxmox'): string => t(source === 'host' ? 'netpolicy.ownerHost' : 'netpolicy.ownerProxmox')

const tabs: PolicyTab[] = ['zones', 'flows', 'compliance']
const tab = ref<PolicyTab>('zones')

// One draft per zone card, created on first use.
const memberDrafts = reactive<Record<string, { kind: string; ref: string }>>({})
function memberDraft(zoneKey: string): { kind: string; ref: string } {
  if (!memberDrafts[zoneKey]) memberDrafts[zoneKey] = { kind: 'cidr', ref: '' }
  return memberDrafts[zoneKey]
}
async function submitMember(zoneKey: string): Promise<void> {
  const d = memberDraft(zoneKey)
  if (await addMember(zoneKey, d.kind, d.ref.trim())) d.ref = ''
}

const showFlowForm = ref(false)
const flowDraft = reactive({ src: 'apps', dst: 'admin', proto: 'tcp', ports: '', reason: '' })
async function submitFlow(): Promise<void> {
  const ok = await createFlow({
    src_kind: 'zone', src_ref: flowDraft.src, dst_kind: 'zone', dst_ref: flowDraft.dst,
    proto: flowDraft.proto, ports: flowDraft.ports.trim(), reason: flowDraft.reason.trim(),
  })
  if (ok) {
    flowDraft.ports = ''
    flowDraft.reason = ''
    showFlowForm.value = false
  }
}
async function removeFlow(id: string): Promise<void> {
  const ok = await confirm({
    title: t('netpolicy.deleteFlow'),
    message: t('netpolicy.deleteFlowConfirm'),
    variant: 'danger',
    destructive: true,
  })
  if (ok) await deleteFlow(id)
}

function endpoints(f: NetworkFlowRule) {
  return [{ kind: f.src_kind, ref: f.src_ref }, { kind: f.dst_kind, ref: f.dst_ref }]
}
function flowStatusClass(f: NetworkFlowRule): string {
  if (f.status === 'pending') return 'bg-yellow-lt text-yellow'
  return f.enabled ? 'bg-green-lt text-green' : 'bg-secondary-lt'
}
function flowStatusLabel(f: NetworkFlowRule): string {
  if (f.status === 'pending') return t('netpolicy.statusPending')
  return f.enabled ? t('netpolicy.statusActive') : t('netpolicy.statusDisabled')
}
function flowActions(f: NetworkFlowRule): RowAction[] {
  const actions: RowAction[] = [
    { key: 'delete', label: t('netpolicy.deleteFlow'), icon: IconTrash, tone: 'danger', disabled: busy.value, run: () => { void removeFlow(f.id) } },
  ]
  if (f.status === 'pending') {
    actions.unshift({ key: 'approve', label: t('netpolicy.approve'), icon: IconCheck, primary: true, disabled: busy.value, run: () => { void approveFlow(f.id) } })
  }
  return actions
}

const ackTarget = ref<NetworkPolicyFinding | null>(null)
const ackReason = ref('')
function startAck(f: NetworkPolicyFinding): void {
  ackTarget.value = f
  ackReason.value = ''
}
async function submitAck(): Promise<void> {
  if (!ackTarget.value) return
  if (await ackFinding(ackTarget.value, ackReason.value.trim())) ackTarget.value = null
}

function severityClass(s: FindingSeverity): string {
  return { high: 'bg-red-lt text-red', medium: 'bg-yellow-lt text-yellow', low: 'bg-secondary-lt' }[s]
}
function describeFinding(f: NetworkPolicyFinding): string {
  if (f.code === 'listener_not_in_policy') {
    return t('netpolicy.findings.listener_not_in_policy', {
      port: `${f.detail?.proto}/${f.detail?.port}`,
      process: String(f.detail?.process || '?'),
    })
  }
  if (f.code === 'zone_member_unfiltered') {
    return t('netpolicy.findings.zone_member_unfiltered', { guest: String(f.detail?.guest ?? '') })
  }
  if (f.code === 'flow_declared_not_enforced') {
    return t('netpolicy.findings.flow_declared_not_enforced', {
      src: String(f.detail?.src ?? ''),
      port: `${f.detail?.proto}/${f.detail?.port}`,
    })
  }
  return t('netpolicy.findings.host_without_zone', { address: String(f.detail?.address ?? '') })
}

onMounted(() => { void load() })
</script>
