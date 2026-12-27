<template>
  <div class="card">
    <EmptyState
      v-if="!targets.length"
      :title="t('inventory.noTargets')"
      :subtitle="t('inventory.noTargetsHint')"
    />
    <div
      v-else
      class="list-group list-group-flush"
    >
      <router-link
        v-for="target in targets"
        :key="target.id"
        :to="targetRoute(target)"
        class="list-group-item list-group-item-action"
        :data-test="`target-${target.name}`"
      >
        <div class="row g-2 align-items-center">
          <div class="col-12 col-md-4">
            <div class="fw-medium text-break">
              {{ target.name }}
              <span
                v-if="target.kind !== 'host'"
                class="badge bg-secondary-lt text-secondary ms-1"
              >{{ t(`inventory.targetKind.${target.kind}`) }}</span>
            </div>
            <div class="text-secondary small text-break">
              {{ system(target) }}
            </div>
          </div>
          <div class="col-12 col-md-4">
            <InventoryStatusBadge :status="target.status" />
            <div
              v-if="reason(target)"
              class="small mt-1 text-break"
              data-test="reason"
            >
              {{ reason(target) }}
            </div>
          </div>
          <div class="col-7 col-md-2 small">
            <div v-if="target.security_updates == null">
              <span class="text-secondary">{{ t('inventory.updatesUnknown') }}</span>
            </div>
            <div
              v-else-if="target.security_updates > 0"
              class="text-warning d-flex align-items-center gap-1"
            >
              <IconShieldExclamation
                :size="16"
                class="flex-shrink-0"
                aria-hidden="true"
              />
              {{ t('inventory.updatesPending', target.security_updates) }}
            </div>
            <div
              v-else
              class="text-secondary"
            >
              {{ t('inventory.updatesNone') }}
            </div>
            <div
              v-if="target.security_updates_incomplete"
              class="text-warning"
              data-test="updates-incomplete"
            >
              {{ t('inventory.updatesIncomplete') }}
            </div>
            <div
              v-if="target.reboot_required"
              class="text-warning d-flex align-items-center gap-1"
            >
              <IconRotateClockwise
                :size="16"
                class="flex-shrink-0"
                aria-hidden="true"
              />
              {{ t('inventory.rebootRequired') }}
            </div>
          </div>
          <div class="col-5 col-md-2 small text-secondary text-end">
            <div v-if="target.collected_at">
              {{ t('inventory.readAt', { time: formatRelativeTime(target.collected_at) }) }}
            </div>
            <div>{{ counts(target) }}</div>
          </div>
        </div>
      </router-link>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconRotateClockwise, IconShieldExclamation } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import InventoryStatusBadge from './InventoryStatusBadge.vue'
import { useInventoryText } from '../lib/useInventoryText'
import { formatRelativeTime } from '../../../composables/useDateFormatter'
import type { InventoryTarget } from '../../../types/generated'
import { sectionCount, targetRoute } from '../lib/inventory'

defineProps<{ targets: InventoryTarget[] }>()
const { t } = useI18n()
const { reason } = useInventoryText()

function system(target: InventoryTarget): string {
  return [target.os, target.kernel && t('inventory.kernelValue', { version: target.kernel })].filter(Boolean).join(' · ')
}

function counts(target: InventoryTarget): string {
  const packages = sectionCount(target, 'packages', target.packages)
  const containers = sectionCount(target, 'containers', target.containers)
  return [
    packages !== null && t('inventory.packagesCount', packages),
    containers !== null && containers > 0 && t('inventory.containersCount', containers),
  ].filter(Boolean).join(' · ')
}
</script>
