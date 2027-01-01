import { ref } from 'vue'

/** A newer version of the application is deployed than the one this page runs. */
export const newVersionReady = ref(false)

const CHECK_INTERVAL_MS = 60 * 60 * 1000

/**
 * Registers the service worker and watches for the next one. Each build stamps its
 * own (vite.config.js), so a new worker means a new version. The page is never
 * reloaded from here: a form may be half filled.
 */
export async function watchForNewVersion(): Promise<void> {
  const container = navigator.serviceWorker
  // The very first worker also takes control of the page, with nothing new to load.
  let controlled = !!container.controller
  container.addEventListener('controllerchange', () => {
    if (controlled) newVersionReady.value = true
    controlled = true
  })

  try {
    const registration = await container.register('/service-worker.js')
    const check = async () => {
      try {
        await registration.update()
      } catch {
        // No network, or workers blocked by the browser: the next check will do.
      }
    }
    setInterval(check, CHECK_INTERVAL_MS)
    window.addEventListener('ss:app-resume', check)
  } catch (error) {
    console.error('[PWA] Service worker registration failed:', error)
  }
}
