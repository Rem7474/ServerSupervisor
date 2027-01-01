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
      <!-- The name's link covers the row: the badge is a link of its own, which cannot sit inside another. -->
      <div
        v-for="target in pagedTargets"
        :key="target.id"
        class="list-group-item list-group-item-action position-relative"
        :data-test="`target-${target.name}`"
      >
        <div class="row g-2 align-items-center">
          <div class="col-12 col-md-4">
            <div class="fw-medium text-break">
              <router-link
                :to="targetRoute(target)"
                class="stretched-link text-reset text-decoration-none"
              >
                {{ target.name }}
              </router-link>
              <span
                v-if="target.kind !== 'host'"
                class="badge bg-secondary-lt text-secondary ms-1"
              >{{ t(`inventory.targetKind.${target.kind}`) }}</span>
            </div>
            <div class="text-secondary small text-break">
              {{ system(target) }}
            </div>
            <VulnMachineBadge
              :target-id="target.id"
              :name="target.name"
              class="position-relative z-2 small"
            />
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
      </div>
    </div>
    <ListFooter
      v-bind="footer"
      @select="setPage"
      @more="nextPage"
    />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconRotateClockwise, IconShieldExclamation } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import ListFooter from '../../../shared/ui/ListFooter.vue'
import { usePagination } from '../../../composables/usePagination'
import InventoryStatusBadge from './InventoryStatusBadge.vue'
import { VulnMachineBadge } from '../../vulnwatch/public'
import { useInventoryText } from '../lib/useInventoryText'
import { formatRelativeTime } from '../../../composables/useDateFormatter'
import type { InventoryTarget } from '../../../types/generated'
import { sectionCount, targetRoute } from '../lib/inventory'

const props = defineProps<{
  targets: InventoryTarget[]
  /** Changes with the filter: the list goes back to its start. */
  resetKey?: string
}>()
const { t } = useI18n()
const { reason } = useInventoryText()
const { pagedItems: pagedTargets, footer, setPage, nextPage } = usePagination({
  items: computed(() => props.targets),
  pageSize: 25,
  allFromTablet: true,
  resetOn: [() => props.resetKey],
})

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
