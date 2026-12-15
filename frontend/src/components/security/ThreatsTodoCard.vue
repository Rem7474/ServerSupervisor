<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconShieldCheck } from '@tabler/icons-vue'
import { formatNumber } from '../../utils/formatters'

interface ThreatIP {
  ip: string
  level?: string
  hits?: number
  unique_paths?: number
  host_count?: number
  blocked?: boolean
  blocked_type?: string | null
  blocked_source?: string | null
}

const props = withDefaults(defineProps<{
  ips: ThreatIP[]
  limit?: number
}>(), { limit: 5 })

defineEmits<{ (e: 'open-timeline', ip: string): void }>()

const { t } = useI18n()

const RANK: Record<string, number> = { CRITICAL: 2, HIGH: 1 }

// An IP needs attention when it is rated high or critical and nothing blocks
// it yet; the worst level first, then the most active.
const pending = computed(() =>
  props.ips
    .filter((ip) => (RANK[ip.level ?? ''] ?? 0) > 0 && !(ip.blocked || ip.blocked_type || ip.blocked_source))
    .sort((a, b) => (RANK[b.level ?? ''] - RANK[a.level ?? '']) || ((b.hits ?? 0) - (a.hits ?? 0)))
)
const shown = computed(() => pending.value.slice(0, props.limit))
</script>

<template>
  <div class="card mb-4">
    <div class="card-header d-flex align-items-center justify-content-between">
      <div>
        <h3 class="card-title mb-0">
          {{ t('security.todoTitle') }}
        </h3>
        <div class="small text-secondary">
          {{ t('security.todoSubtitle') }}
        </div>
      </div>
      <span
        v-if="pending.length"
        class="badge bg-danger-lt text-danger"
      >{{ pending.length }}</span>
    </div>
    <div
      v-if="!pending.length"
      class="card-body d-flex align-items-center gap-2 text-success"
    >
      <IconShieldCheck :size="24" />
      <span>{{ t('security.todoNone') }}</span>
    </div>
    <ul
      v-else
      class="list-group list-group-flush"
    >
      <li
        v-for="ip in shown"
        :key="ip.ip"
        class="list-group-item d-flex align-items-center justify-content-between gap-3"
      >
        <div>
          <span class="font-monospace fw-medium">{{ ip.ip }}</span>
          <span
            class="badge ms-2"
            :class="ip.level === 'CRITICAL' ? 'bg-danger-lt text-danger' : 'bg-warning-lt text-warning'"
          >{{ ip.level }}</span>
          <div class="small text-secondary">
            {{ t('security.todoReason', {
              hits: formatNumber(ip.hits || 0),
              paths: formatNumber(ip.unique_paths || 0),
              hosts: formatNumber(ip.host_count || 0),
            }) }}
          </div>
        </div>
        <button
          type="button"
          class="btn btn-sm btn-outline-primary"
          @click="$emit('open-timeline', ip.ip)"
        >
          {{ t('security.timelineButton') }}
        </button>
      </li>
    </ul>
  </div>
</template>
