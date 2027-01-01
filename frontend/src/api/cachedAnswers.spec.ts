import { describe, it, expect, vi } from 'vitest'
import { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import { api } from './client'
import { subscribeCachedData, subscribeHttpErrors, subscribeNetworkOk } from '../utils/httpErrorBus'

function answer(headers: Record<string, string>, status = 200) {
  return async (config: InternalAxiosRequestConfig) => {
    const response = { data: {}, status, statusText: '', headers, config }
    if (status >= 400) throw new AxiosError('refused', undefined, config, null, response)
    return response
  }
}

describe('answers made up by the service worker', () => {
  it('reports the date of a saved answer instead of a recovered connection', async () => {
    const cached = vi.fn()
    const ok = vi.fn()
    const off = [subscribeCachedData(cached), subscribeNetworkOk(ok)]
    await api.get('/v1/hosts', { adapter: answer({ 'x-ss-cached': 'Tue, 29 Dec 2026 12:05:00 GMT' }) })
    expect(cached).toHaveBeenCalledWith(new Date('2026-12-29T12:05:00Z'))
    expect(ok).not.toHaveBeenCalled()

    await api.get('/v1/hosts', { adapter: answer({ 'x-ss-cached': '' }) })
    expect(cached).toHaveBeenLastCalledWith(null)

    // Not throttled away: the server is back.
    await api.get('/v1/hosts', { adapter: answer({}) })
    expect(ok).toHaveBeenCalledTimes(1)
    off.forEach((stop) => stop())
  })

  it('treats its "no network" 503 as an unreachable server', async () => {
    const errors = vi.fn()
    const stop = subscribeHttpErrors(errors)
    await expect(api.get('/v1/hosts', { adapter: answer({ 'x-ss-offline': '1' }, 503) })).rejects.toThrow()
    expect(errors.mock.calls[0][0].status).toBeNull()
    stop()
  })
})
