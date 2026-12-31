<template>
  <main class="container-fluid py-3">
    <PageLayout
      :title="t('monitoringBoard.title')"
      :parent="{ label: t('monitoring.pageTitle'), to: '/monitoring' }"
    >
      <div class="d-flex flex-wrap align-items-center gap-2 mb-3">
        <span
          v-for="{ level, count } in counts"
          :key="level"
          class="badge"
          :class="BADGES[level]"
          data-test="count"
        >{{ t(`monitoringBoard.count.${level}`, { count }, count) }}</span>
        <span
          v-if="updatedAt"
          class="small text-secondary"
        >{{ t('monitoringBoard.updatedAt', { time: formatTime(updatedAt, true) }) }}</span>

        <div class="d-flex flex-wrap align-items-center gap-2 ms-lg-auto">
          <input
            v-model="search"
            type="search"
            class="form-control form-control-sm board-search"
            :placeholder="t('monitoringBoard.search')"
            :aria-label="t('monitoringBoard.search')"
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
            enterkeyhint="search"
          >
          <div
            v-for="choice in choices"
            :key="choice.name"
            class="btn-group btn-group-sm"
            role="group"
            :aria-label="choice.label"
          >
            <button
              v-for="option in choice.options"
              :key="option.value"
              type="button"
              class="btn"
              :class="{ 'btn-primary': option.active }"
              :aria-pressed="option.active"
              @click="option.select()"
            >
              {{ option.label }}
            </button>
          </div>
        </div>
      </div>

      <div
        v-if="failed"
        class="alert alert-warning"
        role="alert"
      >
        {{ t('monitoringBoard.loadError') }}
      </div>

      <LoadingSkeleton v-if="loading && !all.length && !failed" />
      <EmptyState
        v-else-if="!tiles.length && !failed"
        :title="all.length ? t('monitoringBoard.noMatch') : t('monitoringBoard.none')"
      />
      <div
        v-else
        class="board-grid"
        :class="{ 'board-grid-compact': compact }"
      >
        <BoardTile
          v-for="tile in tiles"
          :key="tile.row.id"
          :tile="tile"
          :bar="bar(tile)"
          :period="period"
          :compact="compact"
        />
      </div>

      <section
        v-if="outages.length"
        class="mt-4"
      >
        <h2 class="h3">
          {{ t('monitoringBoard.outages') }}
        </h2>
        <ul class="board-outages list-unstyled small">
          <li
            v-for="outage in outages"
            :key="`${outage.probe_id}-${outage.started_at}`"
            class="d-flex gap-2"
            data-test="outage"
          >
            <span class="text-secondary text-nowrap">{{ formatDateTime(outage.started_at) }}</span>
            <span class="text-truncate flex-fill">{{ outage.name }}</span>
            <span
              class="text-nowrap"
              :class="{ 'text-danger': !outage.resolved_at }"
            >{{ outageDuration(outage) }}</span>
          </li>
        </ul>
      </section>
    </PageLayout>
  </main>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import PageLayout from '../../../shared/ui/PageLayout.vue'
import type { UptimeBoardOutage } from '../../../types/generated'
import { formatDateTime, formatTime, formatUptime } from '../../../utils/formatters'
import BoardTile from '../components/BoardTile.vue'
import type { Level } from '../lib/board'
import { DENSITIES, PERIODS, useMonitoringBoard } from '../lib/useMonitoringBoard'

const { t } = useI18n()
const { search, period, density, all, tiles, counts, outages, bar, loading, failed, updatedAt } = useMonitoringBoard()

const compact = computed(() => density.value === 'compact')

const choices = computed(() => [
  {
    name: 'period',
    label: t('monitoringBoard.period.label'),
    options: PERIODS.map((value) => ({
      value, label: t(`monitoringBoard.period.${value}`), active: period.value === value, select: () => { period.value = value },
    })),
  },
  {
    name: 'density',
    label: t('monitoringBoard.density.label'),
    options: DENSITIES.map((value) => ({
      value, label: t(`monitoringBoard.density.${value}`), active: density.value === value, select: () => { density.value = value },
    })),
  },
])

const BADGES: Record<Level, string> = {
  down: 'bg-danger text-white',
  warning: 'bg-warning-lt text-warning',
  unknown: 'bg-secondary-lt text-secondary',
  ok: 'bg-success-lt text-success',
  disabled: 'bg-secondary-lt text-secondary',
}

function outageDuration({ started_at, resolved_at }: UptimeBoardOutage): string {
  if (!resolved_at) return t('monitoringBoard.ongoing')
  const seconds = (Date.parse(resolved_at) - Date.parse(started_at)) / 1000
  return seconds < 60 ? t('monitoringBoard.lessThanMinute') : formatUptime(seconds)
}
</script>

<style scoped>
/* As many columns as the screen can hold. */
.board-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr));
  gap: 0.5rem;
}

.board-grid-compact {
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 11rem), 1fr));
  gap: 0.375rem;
}

.board-outages {
  columns: 22rem;
  column-gap: 2rem;
}

.board-outages > li {
  break-inside: avoid;
  padding: 0.125rem 0;
}

.board-search {
  width: 14rem;
}

@media (max-width: 575px) {
  .board-search {
    width: 100%;
  }
}
</style>
