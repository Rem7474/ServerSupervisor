import apiClient from '../../api'
import { useAuthStore } from '../../stores/auth'
import type { Action } from './actions'

export type { Action } from './actions'

/**
 * Whether the signed-in account may do `action`, as told by the server. Pass
 * the host for an action carried out on one: an account may be limited to some
 * hosts. Without a host, the answer is "on at least one".
 *
 * Reactive in a template or a computed. The server stays the only judge: this
 * decides what is shown and which reads are started.
 */
export function can(action: Action, { hostId }: { hostId?: string } = {}): boolean {
  const { access } = useAuthStore()
  if (!access) return false
  if (access.actions.includes(action)) return true
  const granted = hostId === undefined ? Object.values(access.hosts).flat() : (access.hosts[hostId] ?? [])
  return granted.includes(action)
}

let refreshed: Promise<void> | null = null

/** Reads the rights again from the server. Rejects when it cannot be reached. */
export async function refreshAccess(): Promise<void> {
  const { data } = await apiClient.getProfile()
  useAuthStore().setAccess(data.role, data.access)
}

/**
 * Makes sure the rights are known before a page opens. The last known ones are
 * used at once and checked in the background, once per page load.
 */
export async function ensureAccess(): Promise<void> {
  const auth = useAuthStore()
  if (!auth.isAuthenticated) return
  if (!auth.access) refreshed = null
  refreshed ??= refreshAccess().catch(() => { refreshed = null })
  if (!auth.access) await refreshed
}
