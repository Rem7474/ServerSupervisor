import { computed, ref, type Ref } from 'vue'
import api from '../api'
import { getApiErrorMessage } from '../api/client'
import type { LogEntry, LogHitBucket, LogQuery } from '../types/logs'
import { hitStepSeconds, rangeBounds, type LogRange } from '../utils/logs'

export interface LogFilters {
  hostId: string
  q: string
  unit: string
  /** '' = every priority, else keep lines <= this value. */
  priority: string
  range: LogRange
  /** Explicit window (deep links); wins over `range` until the user picks a range. */
  start: string
  end: string
}

export function emptyFilters(): LogFilters {
  return { hostId: '', q: '', unit: '', priority: '', range: '1h', start: '', end: '' }
}

/** Most lines one search returns: the newest. */
export const LOGS_LIMIT = 500

/**
 * Searches centralized logs (one host when `fixedHost` is set, otherwise every
 * host the caller may see) and the matching histogram. A 404 means the server
 * runs with logs disabled: it is exposed as `disabled`, not as an error.
 */
export function useLogs(fixedHost?: Ref<string> | string, initial: Partial<LogFilters> = {}, fallbackError = 'Error') {
  const filters = ref<LogFilters>({ ...emptyFilters(), ...initial })
  const entries = ref<LogEntry[]>([])
  const hits = ref<LogHitBucket[]>([])
  const loading = ref(false)
  const error = ref('')
  const disabled = ref(false)

  const fixed = (): string => (typeof fixedHost === 'string' ? fixedHost : fixedHost?.value ?? '')
  const hostId = computed(() => fixed() || filters.value.hostId)
  const customWindow = computed(() => Boolean(filters.value.start && filters.value.end))

  function query(): LogQuery {
    const f = filters.value
    const win = customWindow.value ? { start: f.start, end: f.end } : rangeBounds(f.range)
    const q: LogQuery = { ...win }
    if (f.q.trim()) q.q = f.q.trim()
    if (f.unit.trim()) q.unit = f.unit.trim()
    if (f.priority !== '') q.priority = Number(f.priority)
    return q
  }

  async function load(): Promise<void> {
    loading.value = true
    error.value = ''
    const q = query()
    const host = hostId.value
    const scoped: LogQuery = host ? { ...q, host_id: host } : q
    try {
      const [list, hist] = await Promise.all([
        fixed() ? api.getHostLogs(fixed(), { ...q, limit: LOGS_LIMIT }) : api.searchLogs({ ...scoped, limit: LOGS_LIMIT }),
        api.getLogHits({
          ...scoped,
          step: customWindow.value ? 60 : hitStepSeconds(filters.value.range),
        }),
      ])
      entries.value = list.data ?? []
      hits.value = hist.data ?? []
      disabled.value = false
    } catch (err: unknown) {
      const status = (err as { response?: { status?: number } })?.response?.status
      if (status === 404) {
        disabled.value = true
        entries.value = []
        hits.value = []
      } else {
        error.value = getApiErrorMessage(err, fallbackError)
      }
    } finally {
      loading.value = false
    }
  }

  /** Picking a relative range drops any explicit deep-link window. */
  function setRange(range: LogRange): void {
    filters.value.range = range
    filters.value.start = ''
    filters.value.end = ''
  }

  return { filters, entries, hits, loading, error, disabled, customWindow, load, setRange }
}
