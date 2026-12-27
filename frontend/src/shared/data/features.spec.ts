import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { effectScope } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { api } from '../../api/client'
import { queryClient } from './queryClient'
import { refreshFeatures, useFeatures } from './features'

const scope = () => {
  const s = effectScope()
  return { features: s.run(() => useFeatures(() => true))!, stop: () => s.stop() }
}

describe('useFeatures', () => {
  beforeEach(() => {
    localStorage.clear()
    queryClient.clear()
  })
  afterEach(() => vi.restoreAllMocks())

  it('hides nothing until the server has answered, nor when it cannot', async () => {
    vi.spyOn(api, 'get').mockRejectedValue(new Error('down'))
    const { features, stop } = scope()
    expect(features.has('proxmox')).toBe(true)
    await flushPromises()
    expect(features.has('proxmox')).toBe(true)
    stop()
  })

  it('follows the answer, and starts the next load from it', async () => {
    const get = vi.spyOn(api, 'get').mockResolvedValue({ data: { proxmox: false, docker: true } })
    const first = scope()
    await flushPromises()
    expect([first.features.has('proxmox'), first.features.has('docker')]).toEqual([false, true])
    first.stop()

    queryClient.clear()
    get.mockReturnValue(new Promise(() => {}))
    const next = scope()
    expect(next.features.has('proxmox')).toBe(false)
    next.stop()
  })

  it('reads again when a connection changes', async () => {
    const get = vi.spyOn(api, 'get').mockResolvedValue({ data: { npm: false } })
    const { features, stop } = scope()
    await flushPromises()
    get.mockResolvedValue({ data: { npm: true } })

    await refreshFeatures()
    await flushPromises()

    expect(features.has('npm')).toBe(true)
    stop()
  })
})
