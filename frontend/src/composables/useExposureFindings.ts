import { ref, type Ref } from 'vue'
import api from '../api'
import { getApiErrorMessage } from '../api/client'
import type { ExposureFinding, ExposureSummary } from '../types/generated'

export interface ExposureFilters {
  severity: string
  status: string
}

/**
 * Loads exposure findings (one host when `hostId` is given, otherwise every
 * host the caller may see) and wraps acknowledge / un-acknowledge so the list
 * is refreshed after each decision.
 */
export function useExposureFindings(hostId?: Ref<string> | string, fallbackError = 'Error') {
  const findings = ref<ExposureFinding[]>([])
  const summary = ref<ExposureSummary | null>(null)
  const loading = ref(false)
  const busy = ref(false)
  const error = ref('')
  const filters = ref<ExposureFilters>({ severity: '', status: 'open' })

  const currentHost = (): string => (typeof hostId === 'string' ? hostId : hostId?.value ?? '')

  async function load(): Promise<void> {
    loading.value = true
    error.value = ''
    const params = { severity: filters.value.severity || undefined, status: filters.value.status || undefined }
    try {
      const host = currentHost()
      const res = host
        ? await api.getHostExposureFindings(host, params)
        : await api.getExposureFindings(params)
      findings.value = res.data ?? []
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, fallbackError)
    } finally {
      loading.value = false
    }
  }

  async function loadSummary(): Promise<void> {
    try {
      summary.value = (await api.getExposureSummary()).data
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, fallbackError)
    }
  }

  async function decide(action: () => Promise<unknown>): Promise<boolean> {
    busy.value = true
    error.value = ''
    try {
      await action()
      await load()
      return true
    } catch (err: unknown) {
      error.value = getApiErrorMessage(err, fallbackError)
      return false
    } finally {
      busy.value = false
    }
  }

  const acknowledge = (id: number, reason: string): Promise<boolean> =>
    decide(() => api.ackExposureFinding(id, reason))
  const unacknowledge = (id: number): Promise<boolean> =>
    decide(() => api.unackExposureFinding(id))

  return { findings, summary, loading, busy, error, filters, load, loadSummary, acknowledge, unacknowledge }
}
