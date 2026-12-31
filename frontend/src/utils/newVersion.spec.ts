import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { newVersionReady, watchForNewVersion } from './newVersion'

function stubContainer(controller: object | null) {
  const update = vi.fn().mockResolvedValue(undefined)
  const container = Object.assign(new EventTarget(), {
    controller,
    register: vi.fn().mockResolvedValue({ update }),
  })
  Object.defineProperty(navigator, 'serviceWorker', { value: container, configurable: true })
  return { container, update }
}

describe('watchForNewVersion', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    newVersionReady.value = false
  })
  afterEach(() => {
    vi.useRealTimers()
    Reflect.deleteProperty(navigator, 'serviceWorker')
  })

  it('reports the worker that replaces the current one', async () => {
    const { container } = stubContainer({})
    await watchForNewVersion()
    expect(newVersionReady.value).toBe(false)
    container.dispatchEvent(new Event('controllerchange'))
    expect(newVersionReady.value).toBe(true)
  })

  it('says nothing for the first worker of a browser, then reports the next one', async () => {
    const { container } = stubContainer(null)
    await watchForNewVersion()
    container.dispatchEvent(new Event('controllerchange'))
    expect(newVersionReady.value).toBe(false)
    container.dispatchEvent(new Event('controllerchange'))
    expect(newVersionReady.value).toBe(true)
  })

  it('checks when the application comes back to the front, and survives a failed check', async () => {
    const { update } = stubContainer({})
    update.mockRejectedValue(new Error('offline'))
    await watchForNewVersion()
    window.dispatchEvent(new Event('ss:app-resume'))
    expect(update).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(60 * 60 * 1000)
    expect(update).toHaveBeenCalledTimes(2)
  })

  it('stays silent when the browser blocks workers', async () => {
    const { container } = stubContainer(null)
    container.register.mockResolvedValue(undefined)
    const uncaught = vi.fn()
    window.addEventListener('error', uncaught)
    await watchForNewVersion()
    window.dispatchEvent(new Event('ss:app-resume'))
    window.removeEventListener('error', uncaught)
    expect(uncaught).not.toHaveBeenCalled()
  })
})
