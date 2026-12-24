<template>
  <div>
    <div class="d-flex flex-wrap gap-2 mb-3">
      <select
        v-model.number="period"
        class="form-select form-select-sm w-auto"
        :aria-label="t('inventory.periodLabel')"
      >
        <option
          v-for="days_ in CHANGE_PERIODS"
          :key="days_"
          :value="days_"
        >
          {{ t('inventory.periodDays', { count: days_ }, days_) }}
        </option>
      </select>
      <select
        v-model="targetId"
        class="form-select form-select-sm w-auto"
        :aria-label="t('inventory.colMachine')"
      >
        <option value="">
          {{ t('inventory.allMachines') }}
        </option>
        <option
          v-for="x in targets"
          :key="x.id"
          :value="x.id"
        >
          {{ x.name }}
        </option>
      </select>
      <select
        v-model="kind"
        class="form-select form-select-sm w-auto"
        :aria-label="t('inventory.colKind')"
        data-test="kind-filter"
      >
        <option value="">
          {{ t('inventory.allKinds') }}
        </option>
        <option
          v-for="k in KINDS"
          :key="k"
          :value="k"
        >
          {{ kindLabel(k) }}
        </option>
      </select>
    </div>

    <div
      v-if="error"
      class="alert alert-danger"
      role="alert"
    >
      {{ error }}
    </div>
    <LoadingSkeleton
      v-if="loading && !days.length"
      variant="list"
    />
    <div
      v-else-if="!days.length && !error"
      class="card"
    >
      <EmptyState
        :title="t('inventory.noChanges')"
        :subtitle="t('inventory.noChangesHint')"
      />
    </div>

    <section
      v-for="d in days"
      :key="d.day"
      class="mb-4"
    >
      <h3 class="mb-2">
        {{ formatDateLong(d.day) }}
      </h3>
      <div class="card">
        <div
          v-for="g in d.groups"
          :key="g.targetId"
          class="inventory-change-group"
        >
          <div class="card-body py-3">
            <div class="d-flex justify-content-between gap-2 mb-2">
              <span class="fw-medium text-break">{{ g.targetName }}</span>
              <span class="text-secondary small text-nowrap">{{ t('inventory.changesCount', g.changes.length) }}</span>
            </div>
            <ul class="list-unstyled mb-0">
              <li
                v-for="c in shown(d.day, g)"
                :key="c.id"
                class="d-flex gap-2 py-1"
                :data-test="`change-${c.id}`"
              >
                <component
                  :is="CHANGE_META[c.change]?.icon ?? IconArrowRight"
                  :size="16"
                  class="flex-shrink-0 mt-1"
                  :class="CHANGE_META[c.change]?.color ?? 'text-secondary'"
                  aria-hidden="true"
                />
                <div class="text-break">
                  <span class="fw-medium">{{ c.kind === 'section' ? sectionLabel(c.name) : c.name }}</span>
                  <span
                    v-if="c.scope"
                    class="text-secondary"
                  > · {{ c.scope }}</span>
                  <span class="text-secondary"> · {{ kindLabel(c.kind) }}</span>
                  <div class="small">
                    <template v-if="c.change === 'updated' && !changeValues(c).imageOnly">
                      <span class="font-monospace text-secondary">{{ changeValues(c).from || t('inventory.versionUnknown') }}</span>
                      <span class="mx-1">→</span>
                      <span class="font-monospace">{{ changeValues(c).to || t('inventory.versionUnknown') }}</span>
                    </template>
                    <template v-else>
                      {{ t(`inventory.change.${changeKey(c)}`) }}
                      <span class="font-monospace">{{ changeValues(c).to || changeValues(c).from }}</span>
                    </template>
                  </div>
                </div>
                <time
                  class="ms-auto text-secondary small text-nowrap"
                  :datetime="c.detected_at"
                >{{ formatTime(c.detected_at) }}</time>
              </li>
            </ul>
            <button
              v-if="g.changes.length > COLLAPSED && !expanded.has(groupKey(d.day, g))"
              type="button"
              class="btn btn-sm btn-ghost-secondary mt-2"
              data-test="expand"
              @click="expanded.add(groupKey(d.day, g))"
            >
              {{ t('inventory.showOthers', g.changes.length - COLLAPSED) }}
            </button>
          </div>
        </div>
      </div>
    </section>

    <div
      v-if="nextCursor"
      class="text-center"
    >
      <button
        type="button"
        class="btn"
        :disabled="loading"
        @click="loadMore"
      >
        {{ t('inventory.showOlder') }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconAlertTriangle, IconArrowRight, IconCircleCheck, IconMinus, IconPlus } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { CHANGE_PERIODS, useInventoryChanges, type ChangeGroup } from '../lib/useInventoryChanges'
import { useInventoryText } from '../lib/useInventoryText'
import type { InventoryChange, InventoryTarget } from '../../../types/generated'
import { formatDateLong, formatTime } from '../../../utils/formatters'
import { changeValues } from '../lib/inventory'

// A weekly upgrade touches hundreds of packages: each machine shows a few first.
const COLLAPSED = 8
const KINDS = ['package', 'container', 'app', 'runtime', 'os', 'kernel', 'section']
const CHANGE_META: Record<string, { icon: Component; color: string }> = {
  updated: { icon: IconArrowRight, color: 'text-primary' },
  added: { icon: IconPlus, color: 'text-success' },
  removed: { icon: IconMinus, color: 'text-secondary' },
  unknown: { icon: IconAlertTriangle, color: 'text-warning' },
  known: { icon: IconCircleCheck, color: 'text-success' },
}

defineProps<{ targets: InventoryTarget[] }>()
const { t } = useI18n()
const { sectionLabel, kindLabel } = useInventoryText()
const { days, nextCursor, loading, error, period, targetId, kind, load, loadMore } = useInventoryChanges()

const expanded = reactive(new Set<string>())
const groupKey = (day: string, g: ChangeGroup): string => `${day}/${g.targetId}`

function shown(day: string, g: ChangeGroup): InventoryChange[] {
  return expanded.has(groupKey(day, g)) ? g.changes : g.changes.slice(0, COLLAPSED)
}

function changeKey(c: InventoryChange): string {
  return changeValues(c).imageOnly ? 'rebuilt' : c.change
}

onMounted(() => void load())
</script>

<style scoped>
.inventory-change-group + .inventory-change-group {
  border-top: 1px solid var(--tblr-border-color);
}
</style>
