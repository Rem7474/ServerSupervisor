import { computed, ref, watch } from 'vue'
import apiClient from '../api'
import { useAuthStore } from '../stores/auth'
import { i18n } from '../i18n'
import type { AttentionItem } from '../types/generated'
import { can, type Action } from '../shared/auth'

export type { AttentionItem }

const REFRESH_INTERVAL_MS = 5 * 60 * 1000

const ATTENTION_I18N_KEYS: Record<string, string> = {
  'host-offline': 'dashboard.attentionHostOffline',
  'hosts-offline': 'dashboard.attentionHostsOffline',
  ssl: 'dashboard.attentionSsl',
  'never-connected': 'dashboard.attentionNeverConnected',
  'proxmox-links': 'dashboard.attentionProxmoxLinks',
  'npm-monitoring': 'dashboard.attentionNpmMonitoring',
  trackers: 'dashboard.attentionTrackers',
  'tracker-drift': 'dashboard.attentionTrackerDrift',
}

// Module-level singleton: App.vue's navbar badge (liaisons Proxmox
// suggérées) and DashboardView's "Attention requise" card both need the
// same numbers — they used to each call getProxmoxLinks('suggested')
// independently and could disagree. Sharing this state (not just hitting
// the same endpoint from two places) is what actually guarantees they
// can't drift apart again. Same "shared composable" pattern as
// useNotifications.ts.
const rawItems = ref<AttentionItem[]>([])
const loading = ref(true)
let refreshTimer: ReturnType<typeof setInterval> | null = null
let watcherReady = false

// An item that asks for a decision is only shown to those who can take it.
const ACTION_BY_KEY: Record<string, Action> = {
  'proxmox-links': 'proxmox.links',
  'npm-monitoring': 'npm.manage',
  trackers: 'webhooks.manage',
  'tracker-drift': 'webhooks.manage',
}

const items = computed<AttentionItem[]>(() =>
  rawItems.value.filter(({ key }) => !ACTION_BY_KEY[key] || can(ACTION_BY_KEY[key])).map((item) => {
    const i18nKey = ATTENTION_I18N_KEYS[item.key]
    if (!i18nKey) return item
    return {
      ...item,
      label: i18n.global.t(i18nKey, { name: item.name ?? '', count: item.count }, item.count),
    }
  })
)

async function refresh(): Promise<void> {
  loading.value = true
  try {
    const res = await apiClient.getAttention()
    rawItems.value = res.data?.items || []
  } catch {
    // Non-critical — keep the last known items on error.
  } finally {
    loading.value = false
  }
}

/**
 * Aggregates signals the backend already detects but that are otherwise only
 * visible by landing on the exact right page (a suggested Proxmox link only
 * shows on that host's detail page, an NPM host with monitoring off only
 * shows in the NPM list, ...). Backed by GET /v1/dashboard/attention
 * (server/internal/services/dashboard), which computes this server-side —
 * this composable used to fetch five separate list endpoints and filter
 * them client-side; that logic now lives in Go so it can't drift from the
 * navbar badge's own computation.
 *
 * Deliberately excludes CVEs and Proxmox node/storage health — those already
 * have their own banners on the Dashboard (GET /apt/cve-summary and the
 * dashboard WebSocket snapshot's proxmox_summary), duplicating them here
 * would just be noise.
 */
export function useAttentionCenter(options: { enabled?: () => boolean } = {}) {
  const auth = useAuthStore()

  // Gated on the isAuthenticated transition (not a bare onMounted call), for
  // the same reason App.vue's old suggested-Proxmox-links poll was: App.vue
  // mounts this composable's first caller once for the whole SPA lifetime,
  // including on the login page — an unconditional call here 401s on every
  // unauthenticated load, and login is a soft router.push (no remount), so
  // onMounted alone would never fire again once the user actually signs in.
  // `enabled` lets App.vue keep standalone pages (public status) silent.
  if (!watcherReady) {
    watcherReady = true
    watch(
      () => auth.isAuthenticated && (options.enabled?.() ?? true),
      (active) => {
        if (active) {
          void refresh()
          if (!refreshTimer) refreshTimer = setInterval(() => { void refresh() }, REFRESH_INTERVAL_MS)
        } else {
          rawItems.value = []
          if (refreshTimer) {
            clearInterval(refreshTimer)
            refreshTimer = null
          }
        }
      },
      { immediate: true }
    )
  }

  return { loading, items, refresh }
}
