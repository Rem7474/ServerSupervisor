import { computed, reactive, ref } from 'vue'
import api from '../api'
import { getApiErrorMessage } from '../api/client'
import { addToast } from './useGlobalToast'
import { useConfirmDialog } from './useConfirmDialog'
import { useServerPages } from './useServerPages'
import type { DomainDetailsParams } from '../types/security'
import { i18n } from '../i18n'

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- GetDomainDetails is an ad-hoc server-side aggregate (map[string]any), no Go model to type against — see types/security.ts
type AnyRecord = Record<string, any>

export type DomainDetailsSortKey = 'time' | 'status' | 'bytes'
export type DomainDetailsSortDir = 'asc' | 'desc'
export type DomainDetailsFilterKey = 'status' | 'method' | 'path' | 'ip'

const PAGE_SIZE = 25

// Shared behind the "Détails domaine" drawer used by ExposureDomainsPanel,
// TrafficOverviewPanel and ThreatsPanel (via useBot.ts) — each of those used
// to hand-roll its own copy of this same show/loading/details/open/close
// state and a fixed 300-row, unfilterable fetch. Centralizing it here means
// the interactive filter/sort/pagination behavior only has to be written
// (and fixed) once.
export function useDomainDetails() {
  const dialog = useConfirmDialog()
  const show = ref(false)
  const domain = ref('')
  const period = ref('24h')
  const error = ref('')
  // The aggregates of the last answer; its request rows live in the pages.
  const summary = ref<AnyRecord>({})
  // The server flags a ban only on traffic logged after it: remember ours.
  const banned = new Set<string>()

  // Kept as plain strings (not DomainDetailsParams['status']'s narrower
  // union) so setFilter can stay one generic function for all four keys;
  // narrowed once at the API call boundary below.
  const filters = reactive({
    status: '',
    method: '',
    path: '',
    ip: '',
  })
  const sortKey = ref<DomainDetailsSortKey>('time')
  const sortDir = ref<DomainDetailsSortDir>('desc')
  // Per-IP CrowdSec ban state, keyed by IP so several rows can be blocked
  // independently without one row's spinner/error affecting another.
  const blockState = reactive<Record<string, 'loading' | 'error'>>({})

  const hasActiveFilters = computed(() =>
    !!(filters.status || filters.method || filters.path || filters.ip)
  )

  // Captured at open() from the caller's own current page-level filters
  // (Traffic/Threats' host/source selectors, and now their active time
  // range) — not reactive to them changing while the drawer is open, same as
  // everything else here resetting on open.
  let context: { hostId?: string; source?: string; from?: string; to?: string } = {}

  const pages = useServerPages<AnyRecord, { items: AnyRecord[]; total: number; details: AnyRecord }>({
    pageSize: PAGE_SIZE,
    keyOf: (r) => [r.timestamp, r.host_id, r.source, r.ip, r.method, r.path, r.status, r.bytes, r.user_agent].join('|'),
    read: async (page) => {
      const range = context.from && context.to ? { from: context.from, to: context.to } : undefined
      const res = await api.getDomainDetails(domain.value, period.value, {
        hostId: context.hostId,
        source: context.source,
        page,
        limit: PAGE_SIZE,
        status: (filters.status || undefined) as DomainDetailsParams['status'],
        method: filters.method || undefined,
        path: filters.path || undefined,
        ip: filters.ip || undefined,
        sort: sortKey.value,
        dir: sortDir.value,
      }, range)
      const data: AnyRecord = res.data?.details || {}
      return { items: data.requests || [], total: Number(data.total ?? 0), details: data }
    },
    onBatch: (batch, page) => {
      for (const row of [...batch.items, ...(batch.details.top_clients || [])] as AnyRecord[]) {
        if (banned.has(row.ip)) row.blocked = true
      }
      // An appended page only brings rows: the cards above stay as read.
      summary.value = pages.isPhone.value && page > 1 ? { ...summary.value, total: batch.total } : batch.details
    },
    onError: (e, step) => {
      if (step === 'more') {
        addToast(i18n.global.t('common.loadError'), 'error')
        return
      }
      error.value = getApiErrorMessage(e, i18n.global.t('common.loadError'))
      summary.value = {}
      pages.rows.value = []
      pages.total.value = 0
    },
  })
  const { page, loading, totalPages, footer } = pages
  const details = computed<AnyRecord>(() => (
    Object.keys(summary.value).length ? { ...summary.value, requests: pages.rows.value } : summary.value
  ))

  async function load(target = 1): Promise<void> {
    if (!domain.value) return
    error.value = ''
    await pages.load(target)
  }

  // from/to (ISO 8601 UTC), when the caller's page has a custom range active,
  // let the drawer inherit it instead of silently falling back to 24h —
  // otherwise opening a domain from a custom-ranged Traffic/Threats view
  // would show unrelated data.
  function open(domainName: string, opts: { period?: string; hostId?: string; source?: string; from?: string; to?: string } = {}): void {
    domain.value = domainName
    period.value = opts.period ?? '24h'
    context = { hostId: opts.hostId, source: opts.source, from: opts.from, to: opts.to }
    filters.status = ''
    filters.method = ''
    filters.path = ''
    filters.ip = ''
    sortKey.value = 'time'
    sortDir.value = 'desc'
    pages.reset()
    summary.value = {}
    banned.clear()
    show.value = true
    void load()
  }

  function close(): void {
    show.value = false
    domain.value = ''
    pages.reset()
    summary.value = {}
  }

  function setFilter(key: DomainDetailsFilterKey, value: string): void {
    filters[key] = value
    void load()
  }

  function clearFilters(): void {
    filters.status = ''
    filters.method = ''
    filters.path = ''
    filters.ip = ''
    void load()
  }

  function toggleSort(key: DomainDetailsSortKey): void {
    if (sortKey.value === key) {
      sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
    } else {
      sortKey.value = key
      sortDir.value = 'desc'
    }
    // A grown list starts again; a numbered one keeps its page.
    void load(pages.isPhone.value ? 1 : page.value)
  }

  function setPage(p: number): void {
    if (p < 1 || p > totalPages.value) return
    void load(p)
  }

  // The `blocked` flag on top_clients/requests rows is baked into
  // web_log_requests at ingest time, so it only starts reflecting a ban once
  // new matching traffic arrives — a fresh load() right after a successful
  // block would still show "not blocked" for a while. Patch both arrays in
  // place instead, same optimistic-update idea as useBot.ts's crowdsec ban.
  function markBlockedLocally(ip: string): void {
    banned.add(ip)
    for (const row of (details.value.top_clients || []) as AnyRecord[]) {
      if (row.ip === ip) row.blocked = true
    }
    for (const row of (details.value.requests || []) as AnyRecord[]) {
      if (row.ip === ip) row.blocked = true
    }
  }

  async function blockIP(ip: string, hostId: string, duration = '4h'): Promise<void> {
    if (!hostId) {
      addToast(i18n.global.t('security.blockHostNotFound', { ip }), 'error')
      return
    }

    const confirmed = await dialog.confirm({
      title: i18n.global.t('security.blockIpConfirmTitle', { ip }),
      message: i18n.global.t('security.blockIpConfirmMessage', { ip, duration }),
      variant: 'danger',
    })
    if (!confirmed) return

    blockState[ip] = 'loading'
    try {
      await api.blockCrowdSecIP(ip, hostId, duration)
      delete blockState[ip]
      markBlockedLocally(ip)
      addToast(i18n.global.t('security.blockIpSuccess', { ip, duration }), 'success')
    } catch (e: unknown) {
      blockState[ip] = 'error'
      addToast(i18n.global.t('security.blockIpError', { ip, message: getApiErrorMessage(e) }), 'error')
    }
  }

  return {
    show,
    domain,
    period,
    loading,
    error,
    details,
    filters,
    sortKey,
    sortDir,
    page,
    pageSize: PAGE_SIZE,
    totalPages,
    footer,
    more: pages.more,
    hasActiveFilters,
    blockState,
    open,
    close,
    setFilter,
    clearFilters,
    toggleSort,
    setPage,
    blockIP,
  }
}
