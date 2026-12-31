<template>
  <router-link
    :to="monitoringRowLink(row)"
    class="board-tile card text-reset text-decoration-none"
    :class="`board-tile-${tile.level}`"
    :title="`${row.name} · ${target}`"
    data-test="tile"
  >
    <div class="d-flex align-items-center gap-2">
      <span
        class="status-dot flex-shrink-0"
        :class="DOTS[tile.level]"
        aria-hidden="true"
      />
      <span
        class="fw-medium flex-fill min-w-0"
        :class="narrow ? 'text-break' : 'text-truncate'"
      >{{ row.name }}</span>
      <span class="visually-hidden">{{ t(`monitoringBoard.level.${tile.level}`) }}</span>
      <span
        v-if="row.probe?.enabled && row.probe.last_status === 'up' && row.probe.last_latency_ms != null"
        class="small text-secondary text-nowrap"
      >{{ row.probe.last_latency_ms }} ms</span>
      <span
        v-else-if="!row.probe && cert"
        class="small text-nowrap"
        :class="certClass"
      >{{ certDays }}</span>
    </div>

    <div
      v-if="problem"
      class="small"
      :class="[tile.level === 'down' ? 'text-danger' : 'text-warning', narrow ? 'text-break' : 'text-truncate']"
      :title="problem"
      data-test="problem"
    >
      <template v-if="tile.figures?.down_since">
        <RelativeTime :date="tile.figures.down_since" /> ·
      </template>
      {{ problem }}
    </div>
    <div
      v-else-if="!compact"
      class="small text-secondary text-truncate"
    >
      {{ target }}
    </div>

    <div
      v-if="bar.length"
      class="board-bar"
      :class="{ 'board-bar-dense': bar.length > 60 }"
      role="img"
      :aria-label="t('monitoringBoard.barLabel', { name: row.name })"
    >
      <span
        v-for="slice in bar"
        :key="slice.start.getTime()"
        :class="uptimeDayClass(slice.percent)"
        :title="sliceTitle(slice)"
      />
    </div>

    <dl
      v-if="!compact"
      class="board-figures"
    >
      <template v-if="tile.figures">
        <div>
          <dt>{{ t('monitoringBoard.last24h') }}</dt>
          <dd>{{ percent(tile.figures.uptime_percent_24h) }}</dd>
        </div>
        <div>
          <dt>{{ t('monitoringBoard.last30d') }}</dt>
          <dd>{{ percent(tile.figures.uptime_percent_30d) }}</dd>
        </div>
        <div>
          <dt>{{ t('monitoringBoard.last90d') }}</dt>
          <dd>{{ percent(tile.figures.uptime_percent_90d) }}</dd>
        </div>
        <div>
          <dt>{{ t('monitoringBoard.averageLatency') }}</dt>
          <dd>{{ tile.figures.avg_latency_ms_24h == null ? '–' : `${Math.round(tile.figures.avg_latency_ms_24h)} ms` }}</dd>
        </div>
      </template>
      <div v-if="cert">
        <dt>{{ t('monitoringBoard.certificate') }}</dt>
        <dd :class="certClass">
          {{ row.probe ? certDays : formatDate(cert.valid_to) }}
        </dd>
      </div>
    </dl>
  </router-link>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '../../../composables/useMediaQuery'
import RelativeTime from '../../../components/RelativeTime.vue'
import { formatDate, formatDateTime } from '../../../utils/formatters'
import { monitoringRowLink } from '../../../utils/monitoringRows'
import { formatPercent, uptimeDayClass } from '../../../utils/sla'
import { sslDaysClass } from '../../../utils/statusClasses'
import { localeTag } from '../../../i18n'
import type { BoardTile, Level } from '../lib/board'
import type { BarSlice, Period } from '../lib/useMonitoringBoard'

const props = defineProps<{
  tile: BoardTile
  bar: BarSlice[]
  period: Period
  compact: boolean
}>()

const { t } = useI18n()

// Two compact tiles share a phone's width: names and reasons wrap instead of being cut.
const narrow = useMediaQuery('(max-width: 575.98px)')

const DOTS: Record<Level, string> = {
  down: 'status-red status-dot-animated',
  warning: 'status-yellow',
  unknown: 'status-secondary',
  ok: 'status-green',
  disabled: 'status-secondary',
}

const row = computed(() => props.tile.row)
const cert = computed(() => row.value.cert)
const target = computed(() => row.value.probe?.target ?? `${cert.value?.host}:${cert.value?.port}`)
const certClass = computed(() => sslDaysClass(cert.value?.days_remaining, 'text'))
const certDays = computed(() => {
  const days = cert.value?.days_remaining
  if (days == null) return '–'
  return days < 0 ? t('monitoringBoard.expired') : t('monitoringBoard.days', { count: days }, days)
})

/** Why the tile is not green, in one line. */
const problem = computed(() => {
  const { probe } = row.value
  if (props.tile.level !== 'down' && props.tile.level !== 'warning') return ''
  if (probe?.enabled && probe.last_status === 'down') return probe.last_error || t('monitoringBoard.level.down')
  const days = cert.value?.days_remaining
  if (days != null && days < 0) return t('monitoringBoard.certExpired', { date: formatDate(cert.value?.valid_to) })
  return cert.value?.last_error || t('monitoringBoard.certExpires', { count: days ?? 0 }, days ?? 0)
})

const percent = (value: number | null | undefined): string => (value == null ? '–' : `${formatPercent(value, 2)} %`)

function sliceTitle({ start, percent: value }: BarSlice): string {
  // Days are UTC calendar days: no shift to local time.
  const when = props.period === '24h'
    ? formatDateTime(start)
    : new Intl.DateTimeFormat(localeTag(), { dateStyle: 'medium', timeZone: 'UTC' }).format(start)
  return `${when} · ${value == null ? t('monitoringBoard.noCheck') : percent(value)}`
}
</script>

<style scoped>
.board-tile {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  min-width: 0;
  padding: 0.5rem 0.625rem;
}

.board-tile:hover,
.board-tile:focus-visible {
  background: var(--tblr-bg-surface-secondary);
}

.board-tile-down {
  background: var(--tblr-danger-lt);
}

.board-tile-disabled {
  opacity: 0.6;
}

.board-bar {
  display: flex;
  gap: 1px;
  height: 0.875rem;
}

.board-bar-dense {
  gap: 0;
}

.board-bar > span {
  flex: 1 1 0;
  min-width: 0;
}

.uptime-day-ok {
  background: var(--tblr-success);
}

.uptime-day-warn {
  background: var(--tblr-warning);
}

.uptime-day-down {
  background: var(--tblr-danger);
}

.uptime-day-none {
  background: var(--tblr-border-color);
}

.board-figures {
  display: flex;
  justify-content: space-between;
  gap: 0.375rem;
  margin: auto 0 0;
  font-size: 0.6875rem;
  line-height: 1.3;
  white-space: nowrap;
}

.board-figures dt {
  font-weight: 400;
  color: var(--tblr-secondary);
}

.board-figures dd {
  margin: 0;
}
</style>
