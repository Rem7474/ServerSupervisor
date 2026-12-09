<template>
  <div class="card mb-4">
    <div class="card-header d-flex align-items-center justify-content-between">
      <div class="d-flex align-items-center gap-2">
        <!-- Proxmox logo-style icon -->
        <IconDeviceDesktop
          :size="24"
          class="text-orange"
        />
        <h3 class="card-title mb-0">
          {{ t('proxmox.clusterTitle') }}
        </h3>
        <span
          v-if="clusterName"
          class="text-secondary small"
        >— {{ clusterName }}</span>
      </div>
      <router-link
        to="/proxmox"
        class="btn btn-sm btn-outline-secondary"
      >
        {{ t('proxmox.detailsButton') }}
      </router-link>
    </div>

    <div class="card-body">
      <!-- KPI row -->
      <div class="row g-3 mb-4">
        <div class="col-6 col-md-3">
          <div class="d-flex flex-column">
            <div class="subheader">
              {{ t('proxmox.nodesLabel') }}
            </div>
            <div class="d-flex align-items-baseline gap-1">
              <span
                class="h2 mb-0"
                :class="nodesDown > 0 ? 'text-danger' : 'text-success'"
              >{{ onlineNodes }}</span>
              <span class="text-secondary small">/ {{ nodes.length }}</span>
            </div>
            <div
              v-if="nodesDown > 0"
              class="text-danger small"
            >
              {{ t('proxmox.nodesDownText', { n: nodesDown }) }}
            </div>
          </div>
        </div>
        <div class="col-6 col-md-3">
          <div class="d-flex flex-column">
            <div class="subheader">
              {{ t('proxmox.vmsLxcLabel') }}
            </div>
            <div class="h2 mb-0">
              {{ totalVMs + totalLXC }}
            </div>
            <div class="text-secondary small">
              {{ totalVMs }} VM · {{ totalLXC }} LXC
            </div>
          </div>
        </div>
        <div class="col-6 col-md-3">
          <div class="d-flex flex-column">
            <div class="subheader">
              {{ t('proxmox.cpuClusterLabel') }}
            </div>
            <div
              class="h2 mb-0"
              :class="clusterCpuColor"
            >
              {{ clusterCpuPct.toFixed(1) }}%
            </div>
            <div class="text-secondary small">
              {{ t('proxmox.coresLabel', { n: totalCpus }) }}
            </div>
          </div>
        </div>
        <div class="col-6 col-md-3">
          <div class="d-flex flex-column">
            <div class="subheader">
              {{ t('proxmox.ramClusterLabel') }}
            </div>
            <div
              class="h2 mb-0"
              :class="clusterRamColor"
            >
              {{ clusterRamPct.toFixed(1) }}%
            </div>
            <div class="text-secondary small">
              {{ formatBytes(totalMemUsed) }} / {{ formatBytes(totalMemTotal) }}
            </div>
          </div>
        </div>
      </div>

      <!-- Per-node bars -->
      <div class="row g-2">
        <div
          v-for="node in nodes"
          :key="node.id"
          class="col-12 col-md-6 col-xl-4"
        >
          <router-link
            :to="`/proxmox/nodes/${node.id}`"
            class="text-decoration-none"
          >
            <div class="d-flex align-items-center gap-2 p-2 px-3 rounded node-row">
              <!-- Status dot -->
              <span :class="node.status === 'online' ? 'badge bg-success node-status-dot' : 'badge bg-danger node-status-dot'" />
              <div class="flex-grow-1 min-width-0">
                <div class="d-flex justify-content-between align-items-center mb-1">
                  <span class="fw-semibold text-body small text-truncate">{{ node.node_name }}</span>
                  <span class="text-secondary small ms-2 flex-shrink-0">
                    CPU {{ (node.cpu_usage * 100).toFixed(0) }}%
                    · RAM {{ nodRamPct(node).toFixed(0) }}%
                  </span>
                </div>
                <!-- CPU bar -->
                <div class="progress mb-1 progress-thin node-progress">
                  <div
                    class="progress-bar"
                    :class="cpuBarColor(node.cpu_usage * 100)"
                    :style="{ width: Math.min(node.cpu_usage * 100, 100) + '%' }"
                  />
                </div>
                <!-- RAM bar -->
                <div class="progress progress-thin node-progress">
                  <div
                    class="progress-bar"
                    :class="ramBarColor(nodRamPct(node))"
                    :style="{ width: Math.min(nodRamPct(node), 100) + '%' }"
                  />
                </div>
              </div>
            </div>
          </router-link>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconDeviceDesktop } from '@tabler/icons-vue'
import { getMetricColorClass } from '../../utils/metricColor'
import { formatBytes as formatBytesShared } from '../../utils/formatters'

const { t } = useI18n()

interface ClusterNode {
  id: string | number
  node_name: string
  status: string
  cluster_name?: string
  cpu_usage: number
  cpu_count?: number
  mem_used?: number
  mem_total?: number
  vm_count?: number
  lxc_count?: number
}

const props = withDefaults(defineProps<{
  nodes?: ClusterNode[]
}>(), {
  nodes: () => [],
})

const clusterName = computed(() => {
  const n = props.nodes.find((node) => node.cluster_name)
  return n?.cluster_name || ''
})

const onlineNodes = computed(() => props.nodes.filter((n) => n.status === 'online').length)
const nodesDown = computed(() => props.nodes.filter((n) => n.status !== 'online').length)

const totalVMs = computed(() => props.nodes.reduce((s, n) => s + (n.vm_count || 0), 0))
const totalLXC = computed(() => props.nodes.reduce((s, n) => s + (n.lxc_count || 0), 0))
const totalCpus = computed(() => props.nodes.reduce((s, n) => s + (n.cpu_count || 0), 0))
const totalMemTotal = computed(() => props.nodes.reduce((s, n) => s + (n.mem_total || 0), 0))
const totalMemUsed = computed(() => props.nodes.reduce((s, n) => s + (n.mem_used || 0), 0))

const clusterCpuPct = computed(() => {
  const online = props.nodes.filter((n) => n.status === 'online')
  const totalW = online.reduce((s, n) => s + (n.cpu_count || 1), 0)
  if (totalW === 0) return 0
  const weighted = online.reduce((s, n) => s + (n.cpu_usage || 0) * (n.cpu_count || 1), 0)
  return (weighted / totalW) * 100
})

const clusterRamPct = computed(() => {
  if (totalMemTotal.value === 0) return 0
  return (totalMemUsed.value / totalMemTotal.value) * 100
})

const clusterCpuColor = computed(() => getMetricColorClass(clusterCpuPct.value))
const clusterRamColor = computed(() => getMetricColorClass(clusterRamPct.value))

function nodRamPct(node: ClusterNode): number {
  if (!node.mem_total) return 0
  return ((node.mem_used || 0) / node.mem_total) * 100
}

function cpuBarColor(pct: number): string {
  return getMetricColorClass(pct, 'bg')
}

function ramBarColor(pct: number): string {
  return getMetricColorClass(pct, 'bg')
}

function formatBytes(bytes: number): string {
  return formatBytesShared(bytes || 0)
}
</script>

<style scoped>
.node-row {
  background-color: var(--tblr-bg-surface-secondary);
  border: 1px solid var(--tblr-border-color);
  transition: background-color 0.15s ease, border-color 0.15s ease;
}

.node-row:hover {
  background-color: rgba(var(--tblr-primary-rgb), 0.08);
  border-color: var(--ss-border-strong);
}

.node-progress {
  background-color: var(--ss-overlay-light);
}
.min-width-0 {
  min-width: 0;
}

.node-status-dot {
  width: 8px;
  height: 8px;
  padding: 0;
  border-radius: 50%;
  flex-shrink: 0;
}

.progress-thin {
  height: 4px;
}
</style>
