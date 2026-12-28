import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import axios, { type AxiosError } from 'axios'
import { setLocale } from '../i18n'
import { subscribeHttpErrors, type HttpErrorEvent } from '../utils/httpErrorBus'
import { api, getApiErrorMessage } from './client'

/** Drives the response interceptor's error branch directly. */
function rejectWith(error: unknown): Promise<unknown> {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const handlers = (api.interceptors.response as any).handlers as {
    rejected: (e: unknown) => Promise<unknown>
  }[]
  const rejected = handlers.find((h) => h?.rejected)?.rejected
  if (!rejected) throw new Error('no response-error interceptor registered')
  return rejected(error).catch((e: unknown) => e)
}

function axiosErrorWithStatus(status: number | null, method = 'post'): AxiosError {
  return {
    isAxiosError: true,
    name: 'AxiosError',
    message: 'boom',
    toJSON: () => ({}),
    config: { method } as AxiosError['config'],
    response: status === null ? undefined : ({ status } as AxiosError['response']),
  } as AxiosError
}

describe('api/client', () => {
  let events: HttpErrorEvent[]
  let unsubscribe: () => void

  beforeEach(() => {
    setActivePinia(createPinia())
    setLocale('fr')
    events = []
    unsubscribe = subscribeHttpErrors((e) => events.push(e))
  })

  afterEach(() => {
    unsubscribe()
    vi.restoreAllMocks()
  })

  describe('getApiErrorMessage', () => {
    it('prefers the response payload error over the thrown message', () => {
      const error = { response: { data: { error: 'host unreachable' } }, message: 'Request failed' }
      expect(getApiErrorMessage(error)).toBe('host unreachable')
    })

    it('falls back to a translated generic message', () => {
      expect(getApiErrorMessage({})).toBe('Une erreur est survenue')
      setLocale('en')
      expect(getApiErrorMessage({})).toBe('Something went wrong')
    })

    it('honours an explicit fallback over the generic one', () => {
      expect(getApiErrorMessage({}, 'Impossible de charger')).toBe('Impossible de charger')
    })

    // The server's text follows the Accept-Language it received; a known
    // i18nKey is resolved client-side so it always matches the UI language.
    it('resolves a catalogued i18nKey in the UI language over the server text', () => {
      const error = { response: { data: { error: 'node not found', i18nKey: 'NODE_NOT_FOUND' } } }
      expect(getApiErrorMessage(error)).toBe('nœud non trouvé')
      setLocale('en')
      expect(getApiErrorMessage(error)).toBe('node not found')
    })

    it('interpolates i18nKey params', () => {
      setLocale('en')
      const error = { response: { data: { error: 'ignored', i18nKey: 'GIT_PROVIDER_ERROR', params: { provider: 'GitHub', status: '503' } } } }
      expect(getApiErrorMessage(error)).toContain('503')
    })

    it('keeps the server text when the i18nKey is unknown to this frontend', () => {
      const error = { response: { data: { error: 'upstream says no', i18nKey: 'NOT_A_REAL_KEY' } } }
      expect(getApiErrorMessage(error)).toBe('upstream says no')
    })

    it('never shows axios transport jargon, only the translated fallback', () => {
      const error = { isAxiosError: true, message: 'Network Error' }
      expect(getApiErrorMessage(error, 'Impossible de charger')).toBe('Impossible de charger')
    })

    it('still shows the message of a plain thrown Error', () => {
      expect(getApiErrorMessage(new Error('La création a été annulée.'))).toBe('La création a été annulée.')
    })
  })

  describe('request interceptor', () => {
    function runRequest(method = 'get'): Record<string, string> {
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      const handlers = (api.interceptors.request as any).handlers as {
        fulfilled: (c: { method: string; headers: Record<string, string> }) => { headers: Record<string, string> }
      }[]
      const fulfilled = handlers.find((h) => h?.fulfilled)?.fulfilled
      if (!fulfilled) throw new Error('no request interceptor registered')
      return fulfilled({ method, headers: {} }).headers
    }

    it('sends the UI language, not the browser one, as Accept-Language', () => {
      expect(runRequest()['Accept-Language']).toBe('fr-FR')
      setLocale('en')
      expect(runRequest('post')['Accept-Language']).toBe('en-US')
    })
  })

  describe('response error interceptor', () => {
    it.each([
      [403, 'common.httpForbidden'],
      [502, 'common.httpBadGateway'],
      [500, 'common.httpServerError'],
    ])('emits a translated message for HTTP %i', async (status) => {
      await rejectWith(axiosErrorWithStatus(status))

      expect(events).toHaveLength(1)
      expect(events[0].status).toBe(status)
      expect(events[0].message).not.toMatch(/^common\./)
      expect(events[0].message.length).toBeGreaterThan(0)
    })

    it('stays silent on a refused read, which the user did not ask for', async () => {
      await rejectWith(axiosErrorWithStatus(403, 'get'))
      expect(events).toHaveLength(0)
    })

    it('reports a transport failure (no response) with a null status', async () => {
      await rejectWith(axiosErrorWithStatus(null))

      expect(events).toHaveLength(1)
      expect(events[0].status).toBeNull()
      expect(events[0].message).toBe('Erreur réseau : impossible de joindre le serveur')
    })

    it('emits in the active language, not the build-time default', async () => {
      setLocale('en')
      await rejectWith(axiosErrorWithStatus(403))

      expect(events[0].message).toBe("You don't have permission to perform this action")
    })

    it('does not emit for a 401 — that path logs out instead', async () => {
      await rejectWith(axiosErrorWithStatus(401))

      expect(events).toHaveLength(0)
    })

    it('leaves a refused sign-in to the form, without reloading it', async () => {
      const replace = vi.spyOn(window.location, 'replace').mockImplementation(() => {})
      vi.resetModules()
      const client = await import('./client')
      const [handler] = (client.api.interceptors.response as unknown as { handlers: { rejected: (e: unknown) => Promise<unknown> }[] }).handlers
      const reject = (url: string) => handler!.rejected({ ...axiosErrorWithStatus(401), config: { method: 'post', url } }).catch(() => {})

      for (const url of ['/auth/login', '/auth/webauthn/login/finish', '/auth/webauthn/login/discoverable/finish']) await reject(url)
      await new Promise((resolve) => setTimeout(resolve, 20))
      expect(replace).not.toHaveBeenCalled()

      await reject('/v1/auth/webauthn/register/begin')
      await vi.waitFor(() => expect(replace).toHaveBeenCalledTimes(1))
      replace.mockRestore()
    })

    it('leaves /login to the sign-out that is under way', async () => {
      const replace = vi.spyOn(window.location, 'replace').mockImplementation(() => {})
      const late401 = async () => {
        vi.resetModules()
        const client = await import('./client')
        const handlers = (client.api.interceptors.response as unknown as { handlers: { rejected: (e: unknown) => Promise<unknown> }[] }).handlers
        return { client, reject: () => handlers[0]!.rejected(axiosErrorWithStatus(401)).catch(() => {}) }
      }

      const expired = await late401()
      await expired.reject()
      await vi.waitFor(() => expect(replace).toHaveBeenCalledTimes(1))

      replace.mockClear()
      const signingOut = await late401()
      signingOut.client.claimLoginRedirect()
      await signingOut.reject()
      await new Promise((resolve) => setTimeout(resolve, 20))
      expect(replace).not.toHaveBeenCalled()
      replace.mockRestore()
    })

    it('stays silent on a cancelled request', async () => {
      // axios.isCancel() keys off the __CANCEL__ marker CanceledError sets,
      // not the error code — a hand-rolled lookalike would fall through.
      await rejectWith(new axios.CanceledError('canceled'))

      expect(events).toHaveLength(0)
    })

    it('always rejects, never swallows the error', async () => {
      const original = axiosErrorWithStatus(500)
      const returned = await rejectWith(original)

      expect(returned).toBe(original)
    })
  })
})
