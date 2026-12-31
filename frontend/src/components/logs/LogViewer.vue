<template>
  <div>
    <EmptyState
      v-if="disabled"
      data-test="logs-disabled"
      :title="t('logs.disabledTitle')"
      :description="t('logs.disabledHint')"
      :cta-label="timelineLabel"
      @cta="emit('open-timeline')"
    />
    <template v-else>
      <div class="card mb-3">
        <form
          class="card-body"
          @submit.prevent="submit"
        >
          <div class="row g-2 align-items-end">
            <div
              v-if="!hostId"
              class="col-12 col-md-3"
            >
              <label
                class="form-label"
                for="logs-host"
              >{{ t('logs.host') }}</label>
              <select
                id="logs-host"
                v-model="filters.hostId"
                class="form-select form-select-sm"
                data-test="host-filter"
                @change="submit"
              >
                <option value="">
                  {{ t('logs.allHosts') }}
                </option>
                <option
                  v-for="h in hosts"
                  :key="h.id"
                  :value="h.id"
                >
                  {{ h.name || h.hostname }}
                </option>
              </select>
            </div>
            <div class="col-12 col-md">
              <label
                class="form-label"
                for="logs-q"
              >{{ t('logs.search') }}</label>
              <input
                id="logs-q"
                v-model="filters.q"
                type="search"
                class="form-control form-control-sm"
                :placeholder="t('logs.searchPlaceholder')"
                data-test="q-filter"
                autocapitalize="none"
                autocorrect="off"
                spellcheck="false"
                enterkeyhint="search"
              >
            </div>
            <div class="col-6 col-md-2">
              <label
                class="form-label"
                for="logs-unit"
              >{{ t('logs.unit') }}</label>
              <input
                id="logs-unit"
                v-model="filters.unit"
                class="form-control form-control-sm"
                :placeholder="t('logs.unitPlaceholder')"
                data-test="unit-filter"
                autocapitalize="none"
                autocorrect="off"
                spellcheck="false"
                enterkeyhint="search"
              >
            </div>
            <div class="col-6 col-md-2">
              <label
                class="form-label"
                for="logs-priority"
              >{{ t('logs.level') }}</label>
              <select
                id="logs-priority"
                v-model="filters.priority"
                class="form-select form-select-sm"
                data-test="priority-filter"
                @change="submit"
              >
                <option value="">
                  {{ t('logs.levelAll') }}
                </option>
                <option
                  v-for="(key, n) in PRIORITY_KEYS"
                  :key="key"
                  :value="String(n)"
                >
                  {{ t(`logs.priority.${key}`) }}
                </option>
              </select>
            </div>
            <div class="col-12 col-md-auto">
              <div
                class="btn-group btn-group-sm"
                role="group"
                :aria-label="t('logs.range')"
              >
                <button
                  v-for="r in LOG_RANGES"
                  :key="r"
                  type="button"
                  class="btn"
                  :class="{ active: !customWindow && filters.range === r }"
                  :data-test="`range-${r}`"
                  @click="pickRange(r)"
                >
                  {{ r }}
                </button>
              </div>
            </div>
          </div>
          <div
            v-if="customWindow"
            class="form-hint mt-2"
            data-test="custom-window"
          >
            {{ t('logs.customWindow', { start: formatDateTimeSeconds(filters.start), end: formatDateTimeSeconds(filters.end) }) }}
          </div>
          <button
            type="submit"
            class="btn btn-primary w-100 mt-2 d-md-none"
          >
            {{ t('logs.submit') }}
          </button>
        </form>
      </div>

      <div
        v-if="error"
        class="alert alert-danger"
        role="alert"
      >
        {{ error }}
      </div>

      <div
        v-if="bars.length"
        class="card mb-3"
      >
        <div
          class="card-body d-flex align-items-end gap-1"
          style="height: 72px"
          data-test="hits"
          role="img"
          :aria-label="t('logs.histogram', { n: total })"
        >
          <div
            v-for="b in bars"
            :key="b.time"
            class="bg-primary flex-fill"
            :style="{ height: b.pct + '%', minHeight: '2px', opacity: 0.8 }"
            :title="`${formatDateTimeSeconds(b.time)} — ${b.count}`"
          />
        </div>
        <div
          class="card-footer d-flex flex-wrap justify-content-between gap-2 py-2 small text-secondary"
          data-test="hits-scale"
        >
          <span>{{ formatDateTime(bars[0].time) }}</span>
          <span>{{ t('logs.histogram', { n: total }) }}</span>
          <span>{{ formatDateTime(bars[bars.length - 1].time) }}</span>
        </div>
      </div>

      <div class="card">
        <LoadingSkeleton
          v-if="loading && !entries.length"
          class="card-body"
          variant="table"
          :lines="6"
        />
        <EmptyState
          v-else-if="!entries.length"
          data-test="no-logs"
          :title="t('logs.empty')"
          :cta-label="timelineLabel"
          @cta="emit('open-timeline')"
        />
        <div
          v-else
          class="table-responsive"
        >
          <table
            class="table table-vcenter card-table table-sm table-cards"
            role="table"
          >
            <thead>
              <tr>
                <th>{{ t('logs.colTime') }}</th>
                <th>{{ t('logs.level') }}</th>
                <th v-if="!hostId">
                  {{ t('logs.host') }}
                </th>
                <th>{{ t('logs.unit') }}</th>
                <th>{{ t('logs.colMessage') }}</th>
              </tr>
            </thead>
            <tbody role="rowgroup">
              <tr
                v-for="(e, i) in entries"
                :key="i"
                data-test="log-row"
                role="row"
              >
                <td
                  class="text-nowrap text-secondary"
                  role="cell"
                >
                  <span class="d-none d-md-inline">{{ formatDateTimeSeconds(e.time) }}</span>
                  <span
                    class="d-md-none"
                    data-test="log-time-short"
                  >{{ shortTime(i) }}</span>
                </td>
                <td role="cell">
                  <span
                    class="badge"
                    :class="priorityBadgeClass(logPriority(e))"
                  >{{ t(`logs.priority.${PRIORITY_KEYS[logPriority(e)] ?? 'info'}`) }}</span>
                </td>
                <td
                  v-if="!hostId"
                  role="cell"
                >
                  {{ e.fields.hostname || e.fields.host_id }}
                </td>
                <td
                  class="text-nowrap log-unit"
                  :class="{ 'is-open': opened.has(e) }"
                  role="cell"
                >
                  <span>{{ e.fields.unit }}</span>
                </td>
                <td
                  class="text-break font-monospace small tc-full"
                  role="cell"
                >
                  <div
                    class="log-message"
                    :class="{ 'is-open': opened.has(e) }"
                    role="button"
                    tabindex="0"
                    :aria-expanded="opened.has(e)"
                    data-test="log-message"
                    @click="toggle(e)"
                    @keydown.enter="toggle(e)"
                    @keydown.space.prevent="toggle(e)"
                  >
                    {{ e.message }}
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../EmptyState.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import { useLogs } from '../../composables/useLogs'
import { useQueryParam } from '../../shared/lib/useQueryParam'
import { useHostsStore } from '../../stores/hosts'
import { formatDate, formatDateTime, formatDateTimeSeconds, formatTime } from '../../utils/formatters'
import { LOG_RANGES, PRIORITY_KEYS, logPriority, priorityBadgeClass, type LogRange } from '../../utils/logs'

const props = defineProps<{
  /** Fixes the host (host detail tab); omit for the cross-host page. */
  hostId?: string
}>()

// On a host page, the timeline tells what happened when the logs do not.
const emit = defineEmits<{ (e: 'open-timeline'): void }>()

const { t } = useI18n()
const timelineLabel = computed(() => (props.hostId ? t('logs.viewTimeline') : ''))
const hostsStore = useHostsStore()
const hosts = computed(() => hostsStore.hosts)
// The filters live in the address, where deep links (incident window, IP,
// exposure finding) set them too.
const inAddress = {
  hostId: useQueryParam<string>('host_id', ''),
  q: useQueryParam<string>('q', ''),
  unit: useQueryParam<string>('unit', ''),
  priority: useQueryParam<string>('level', ''),
  range: useQueryParam<LogRange>('range', '1h', LOG_RANGES),
  start: useQueryParam<string>('start', ''),
  end: useQueryParam<string>('end', ''),
}
const { filters, entries, hits, loading, error, disabled, customWindow, load, setRange } = useLogs(
  props.hostId,
  {
    hostId: inAddress.hostId.value,
    q: inAddress.q.value,
    unit: inAddress.unit.value,
    priority: inAddress.priority.value,
    range: inAddress.range.value,
    start: inAddress.start.value,
    end: inAddress.end.value,
  },
  t('logs.loadError'),
)

const total = computed(() => hits.value.reduce((n, b) => n + b.count, 0))
const bars = computed(() => {
  const max = Math.max(1, ...hits.value.map((b) => b.count))
  return hits.value.map((b) => ({ ...b, pct: Math.round((b.count / max) * 100) }))
})

// Entries unfolded on a phone, where a message is cut to four lines.
const opened = ref(new Set<object>())

function toggle(entry: object): void {
  if (opened.value.has(entry)) opened.value.delete(entry)
  else opened.value.add(entry)
}

/** Time only, with the date when the day changes or the entry is unfolded. */
function shortTime(i: number): string {
  const entry = entries.value[i]
  const newDay = i === 0 || formatDate(entries.value[i - 1].time) !== formatDate(entry.time)
  return newDay || opened.value.has(entry)
    ? formatDateTimeSeconds(entry.time)
    : formatTime(entry.time, true)
}

function submit(): void {
  for (const key of Object.keys(inAddress) as (keyof typeof inAddress)[]) {
    if (key === 'hostId' && props.hostId) continue
    inAddress[key].value = filters.value[key] as LogRange
  }
  void load()
}

function pickRange(r: LogRange): void {
  setRange(r)
  submit()
}

defineExpose({ load })

onMounted(() => {
  if (!props.hostId && !hostsStore.hosts.length) void hostsStore.fetchHosts()
  void load()
})
</script>

<style scoped>
@media (max-width: 767.98px) {
  .log-unit:not(.is-open) > span {
    display: inline-block;
    white-space: nowrap;
    max-width: 11rem;
    overflow: hidden;
    text-overflow: ellipsis;
    vertical-align: bottom;
  }

  .log-message {
    width: 100%;
    font-size: 0.8125rem;
    cursor: pointer;
  }

  .log-message:not(.is-open) {
    display: -webkit-box;
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 4;
    line-clamp: 4;
  }
}
</style>
