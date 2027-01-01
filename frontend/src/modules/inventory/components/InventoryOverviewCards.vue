<template>
  <div class="row row-cards mb-3">
    <div class="col-lg-7">
      <div class="card h-100">
        <div class="card-body">
          <div class="subheader">
            {{ t('inventory.readingsTitle') }}
          </div>
          <div class="d-flex align-items-baseline gap-2 mb-3">
            <span class="h1 mb-0">{{ currentCount }}<span class="text-secondary fw-normal"> / {{ total }}</span></span>
            <span class="text-secondary">{{ t('inventory.currentOf', currentCount) }}</span>
          </div>
          <div
            class="progress progress-stacked mb-3"
            aria-hidden="true"
          >
            <button
              v-for="s in segments"
              :key="s.status"
              type="button"
              tabindex="-1"
              class="progress-bar border-0 p-0"
              :class="[inventoryStatusMeta(s.status).barClass, { 'opacity-25': filter && filter !== s.status }]"
              :style="{ width: `${(s.count / total) * 100}%` }"
              :title="t(`inventory.status.${s.status}`)"
              @click="emit('toggle', s.status)"
            />
          </div>
          <div
            class="d-flex flex-wrap gap-2"
            role="group"
            :aria-label="t('inventory.filterByStatus')"
          >
            <button
              v-for="s in segments"
              :key="s.status"
              type="button"
              class="btn btn-sm"
              :class="{ active: filter === s.status }"
              :aria-pressed="filter === s.status"
              :data-test="`status-${s.status}`"
              @click="emit('toggle', s.status)"
            >
              <component
                :is="inventoryStatusMeta(s.status).icon"
                :size="14"
                class="icon me-1"
                :class="iconClass(s.status)"
                aria-hidden="true"
              />
              {{ t(`inventory.status.${s.status}`) }}
              <span class="ms-1 fw-bold">{{ s.count }}</span>
            </button>
          </div>
        </div>
      </div>
    </div>
    <div class="col-6 col-lg-3">
      <div class="card h-100">
        <div class="card-body">
          <div class="subheader d-flex align-items-center gap-1">
            <IconShieldExclamation
              :size="16"
              aria-hidden="true"
            />
            {{ t('inventory.securityTitle') }}
          </div>
          <div
            class="h1 mb-1"
            :class="{ 'text-warning': security.updates > 0 }"
            data-test="security-total"
          >
            {{ security.updates }}
          </div>
          <div class="text-secondary small">
            {{ t('inventory.securityMachines', security.machines) }}
          </div>
          <div
            v-if="security.unknown > 0"
            class="text-secondary small"
          >
            {{ t('inventory.securityUnknown', security.unknown) }}
          </div>
        </div>
      </div>
    </div>
    <div class="col-6 col-lg-2">
      <div class="card h-100">
        <div class="card-body">
          <div class="subheader d-flex align-items-center gap-1">
            <IconRotateClockwise
              :size="16"
              aria-hidden="true"
            />
            {{ t('inventory.rebootTitle') }}
          </div>
          <div
            class="h1 mb-1"
            :class="{ 'text-warning': rebootCount > 0 }"
          >
            {{ rebootCount }}
          </div>
          <div class="text-secondary small">
            {{ t('inventory.rebootMachines', rebootCount) }}
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconRotateClockwise, IconShieldExclamation } from '@tabler/icons-vue'
import { inventoryStatusMeta, type InventoryStatus } from '../lib/inventory'

defineProps<{
  segments: { status: InventoryStatus; count: number }[]
  total: number
  currentCount: number
  filter: InventoryStatus | ''
  security: { updates: number; machines: number; unknown: number }
  rebootCount: number
}>()
const emit = defineEmits<{ toggle: [status: InventoryStatus] }>()
const { t } = useI18n()

function iconClass(status: InventoryStatus): string {
  return inventoryStatusMeta(status).badgeClass.split(' ')[1] ?? ''
}
</script>
