import { computed, ref } from 'vue'
import api from '../api'
import type { ExposureSummary } from '../types/generated'

const EMPTY: ExposureSummary = { critical: 0, high: 0, medium: 0, low: 0 }

/** Open, unacknowledged exposure findings per severity (dashboard card). */
export function useExposureSummary() {
  const summary = ref<ExposureSummary>({ ...EMPTY })
  const total = computed(() => summary.value.critical + summary.value.high + summary.value.medium + summary.value.low)

  // Secondary information: a failed fetch leaves the card hidden rather than
  // raising an error on the page that embeds it.
  async function load(): Promise<void> {
    try {
      summary.value = (await api.getExposureSummary()).data
    } catch {
      summary.value = { ...EMPTY }
    }
  }

  return { summary, total, load }
}
