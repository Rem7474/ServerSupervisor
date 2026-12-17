import { ref, type Ref } from 'vue'
import api from '../api'
import { getApiErrorMessage } from '../api/client'
import type { HostExposureSurface } from '../types/generated'

/** One host's listening sockets and Docker/SSH posture. */
export function useExposureSurface(hostId: Ref<string> | string, fallbackError: string) {
  const surface = ref<HostExposureSurface | null>(null)
  const error = ref('')

  async function load(): Promise<void> {
    error.value = ''
    try {
      const id = typeof hostId === 'string' ? hostId : hostId.value
      surface.value = (await api.getHostExposureSurface(id)).data
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, fallbackError)
    }
  }

  return { surface, error, load }
}
