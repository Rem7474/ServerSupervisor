import { describe, it, expect, beforeEach, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useAuthStore, readCookie } from './auth'

function setCookie(name: string, value: string): void {
  document.cookie = `${name}=${value}; path=/`
}

describe('stores/auth', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  describe('readCookie', () => {
    it('returns the decoded value of a matching cookie', () => {
      setCookie('ss_csrf', 'abc123')
      expect(readCookie('ss_csrf')).toBe('abc123')
    })

    it('returns an empty string when the cookie is absent', () => {
      expect(readCookie('nonexistent_cookie')).toBe('')
    })

    it('url-decodes the value', () => {
      setCookie('ss_csrf', encodeURIComponent('a b+c'))
      expect(readCookie('ss_csrf')).toBe('a b+c')
    })

    it('falls back to the raw value when decoding fails', () => {
      // "%" alone is not a valid escape sequence — decodeURIComponent throws.
      setCookie('ss_csrf', '%')
      expect(readCookie('ss_csrf')).toBe('%')
    })
  })

  describe('hydration on store creation', () => {
    it('starts logged out when localStorage is empty', () => {
      setActivePinia(createPinia())
      const store = useAuthStore()
      expect(store.role).toBe('')
      expect(store.isAuthenticated).toBe(false)
    })

    it('restores role/username directly from their own localStorage keys', () => {
      localStorage.setItem('role', 'admin')
      localStorage.setItem('username', 'alice')
      setActivePinia(createPinia())

      const store = useAuthStore()
      expect(store.role).toBe('admin')
      expect(store.username).toBe('alice')
    })

    it('falls back to the persisted "user" blob when the role/username keys are absent', () => {
      localStorage.setItem('user', JSON.stringify({ role: 'operator', username: 'bob' }))
      setActivePinia(createPinia())

      const store = useAuthStore()
      expect(store.role).toBe('operator')
      expect(store.username).toBe('bob')
    })

    it('does not throw and starts logged out when the persisted "user" blob is corrupted', () => {
      localStorage.setItem('user', '{not json')
      setActivePinia(createPinia())

      let store: ReturnType<typeof useAuthStore> | undefined
      expect(() => { store = useAuthStore() }).not.toThrow()
      expect(store!.role).toBe('')
    })

    it('restores mustChangePassword from localStorage', () => {
      localStorage.setItem('mustChangePassword', 'true')
      setActivePinia(createPinia())

      const store = useAuthStore()
      expect(store.mustChangePassword).toBe(true)
    })
  })

  describe('setAuth / logout', () => {
    beforeEach(() => {
      setActivePinia(createPinia())
    })

    it('sets role/username/mustChangePassword and persists them to localStorage', () => {
      const store = useAuthStore()
      store.setAuth({ role: 'admin', must_change_password: true }, 'alice')

      expect(store.role).toBe('admin')
      expect(store.username).toBe('alice')
      expect(store.mustChangePassword).toBe(true)
      expect(localStorage.getItem('role')).toBe('admin')
      expect(localStorage.getItem('username')).toBe('alice')
      expect(localStorage.getItem('mustChangePassword')).toBe('true')
      expect(JSON.parse(localStorage.getItem('user') || 'null')).toEqual({ username: 'alice', role: 'admin' })
    })

    it('prefers the username returned by the server over the one passed in', () => {
      const store = useAuthStore()
      store.setAuth({ role: 'admin', username: 'server-name' }, 'login-name')
      expect(store.username).toBe('server-name')
    })

    it('logout clears state and every persisted key', () => {
      const store = useAuthStore()
      store.setAuth({ role: 'admin' }, 'alice')
      localStorage.setItem('features', '{"docker":false}')

      store.logout()

      expect(store.role).toBe('')
      expect(store.username).toBe('')
      expect(store.isAuthenticated).toBe(false)
      for (const key of ['role', 'username', 'user', 'mustChangePassword', 'features']) {
        expect(localStorage.getItem(key)).toBeNull()
      }
    })

    it('clearMustChangePassword flips the flag without touching role/username', () => {
      const store = useAuthStore()
      store.setAuth({ role: 'admin', must_change_password: true }, 'alice')

      store.clearMustChangePassword()

      expect(store.mustChangePassword).toBe(false)
      expect(localStorage.getItem('mustChangePassword')).toBe('false')
      expect(store.role).toBe('admin')
    })
  })

  describe('access', () => {
    beforeEach(() => {
      localStorage.clear()
      setActivePinia(createPinia())
    })

    it('forgets the rights of the previous account at sign-in and at sign-out', () => {
      const store = useAuthStore()
      const access = { actions: ['users.manage'], restricted: false, hosts: {} }
      store.setAccess('admin', access)
      store.setAuth({ role: 'viewer' }, 'bob')
      expect(store.access).toBeNull()
      store.setAccess('admin', access)
      store.logout()
      expect(store.access).toBeNull()
      expect(localStorage.getItem('access')).toBeNull()
    })

    it('empties the offline copies of API answers at sign-out, not the application itself', async () => {
      const removed: string[] = []
      vi.stubGlobal('caches', {
        keys: () => Promise.resolve(['serversupervisor-static-v1', 'serversupervisor-runtime-v1']),
        delete: (name: string) => { removed.push(name); return Promise.resolve(true) },
      })
      useAuthStore().logout()
      await vi.waitFor(() => expect(removed).toEqual(['serversupervisor-runtime-v1']))
      vi.unstubAllGlobals()
    })
  })
})
