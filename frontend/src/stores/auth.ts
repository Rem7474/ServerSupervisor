import { defineStore } from 'pinia'
import { ref, computed, Ref, ComputedRef } from 'vue'
import type { AccountAccess } from '../types/generated'

interface User {
  username: string
  role: string
}

interface AuthData {
  role: string
  username?: string
  must_change_password?: boolean
  csrf_token?: string
}

/**
 * Read a non-httpOnly cookie value by name. Returns '' when absent.
 * Used to pick up the CSRF token cookie ss_csrf written by the backend on
 * login/refresh so we can echo it back in X-CSRF-Token.
 */
export function readCookie(name: string): string {
  const prefix = `${name}=`
  const parts = document.cookie ? document.cookie.split('; ') : []
  for (const part of parts) {
    if (part.startsWith(prefix)) {
      try {
        return decodeURIComponent(part.slice(prefix.length))
      } catch {
        return part.slice(prefix.length)
      }
    }
  }
  return ''
}

const CSRF_COOKIE = 'ss_csrf'

function readStoredAccess(): AccountAccess | null {
  try {
    return JSON.parse(localStorage.getItem('access') || 'null')
  } catch {
    return null
  }
}

// The service worker keeps API answers for offline use: the next account on
// this device must not find them.
async function clearRuntimeCaches(): Promise<void> {
  // The worker also drops the answers still on their way.
  navigator.serviceWorker?.controller?.postMessage({ type: 'SIGN_OUT' })
  if (!('caches' in window)) return
  try {
    const names = await caches.keys()
    await Promise.all(names.filter((name) => name.includes('-runtime')).map((name) => caches.delete(name)))
  } catch {
    // Storage blocked by the browser: there is no copy to remove.
  }
}

export const useAuthStore = defineStore('auth', () => {
  let persistedUser: User | null
  try {
    persistedUser = JSON.parse(localStorage.getItem('user') || 'null')
  } catch {
    persistedUser = null
  }

  // Only non-sensitive fields persist across reloads. The session is held by
  // the httpOnly cookie set by the server; the CSRF token is mirrored in a
  // readable cookie picked up by the axios interceptor.
  const role: Ref<string> = ref(localStorage.getItem('role') || persistedUser?.role || '')
  const username: Ref<string> = ref(localStorage.getItem('username') || persistedUser?.username || '')
  const user: Ref<User> = ref({
    username: username.value,
    role: role.value,
  })
  const mustChangePassword: Ref<boolean> = ref(localStorage.getItem('mustChangePassword') === 'true')

  // What the server lets this account do. Read it through can() (shared/auth).
  const access: Ref<AccountAccess | null> = ref(readStoredAccess())

  const isAuthenticated: ComputedRef<boolean> = computed(() => !!role.value)
  const csrfToken: ComputedRef<string> = computed(() => readCookie(CSRF_COOKIE))

  function setAuth(data: AuthData, usernameValue: string): void {
    access.value = null
    localStorage.removeItem('access')
    role.value = data.role
    username.value = data.username || usernameValue
    const nextUser: User = { username: username.value, role: data.role }
    user.value = nextUser
    mustChangePassword.value = !!data.must_change_password
    localStorage.setItem('role', data.role)
    localStorage.setItem('username', username.value)
    localStorage.setItem('user', JSON.stringify(nextUser))
    localStorage.setItem('mustChangePassword', data.must_change_password ? 'true' : 'false')
  }

  function setAccess(nextRole: string, nextAccess: AccountAccess): void {
    role.value = nextRole
    user.value = { ...user.value, role: nextRole }
    access.value = nextAccess
    localStorage.setItem('role', nextRole)
    localStorage.setItem('user', JSON.stringify(user.value))
    localStorage.setItem('access', JSON.stringify(nextAccess))
  }

  function clearMustChangePassword(): void {
    mustChangePassword.value = false
    localStorage.setItem('mustChangePassword', 'false')
  }

  /** Signs out at once; resolves when the offline copies are gone too. */
  async function logout(): Promise<void> {
    role.value = ''
    username.value = ''
    user.value = { username: '', role: '' }
    mustChangePassword.value = false
    access.value = null
    localStorage.removeItem('access')
    localStorage.removeItem('features')
    localStorage.removeItem('role')
    localStorage.removeItem('username')
    localStorage.removeItem('user')
    localStorage.removeItem('mustChangePassword')
    await clearRuntimeCaches()
  }

  return {
    role,
    username,
    user,
    mustChangePassword,
    isAuthenticated,
    csrfToken,
    access,
    setAccess,
    setAuth,
    clearMustChangePassword,
    logout,
  }
})
