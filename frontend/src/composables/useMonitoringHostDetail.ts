import { ref, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { npmApi } from '../api/npm'
import { getApiErrorMessage } from '../api/client'
import { addToast } from './useGlobalToast'
import { saveMonitoringFlag, type NPMMonitoringField } from './useNPM'
import type { NPMProxyHostEnriched } from '../types/npm'
import { i18n } from '../i18n'

// No single-host GET endpoint exists (see api/npm.ts) — the list is small
// (every proxy host across every connected NPM instance), same tradeoff
// useProxmoxGuest.ts already makes fetching all guests to find one by id.
export function useMonitoringHostDetail() {
  const route = useRoute()
  const hostId = route.params.id as string

  const host = ref<NPMProxyHostEnriched | null>(null)
  const loading = ref(true)
  const error = ref('')

  async function load(): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      const res = await npmApi.listAllProxyHosts()
      const found = (res.data.proxy_hosts ?? []).find((h) => h.id === hostId)
      if (!found) {
        error.value = i18n.global.t('monitoring.proxyHostNotFound')
        return
      }
      host.value = found
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e, i18n.global.t('monitoring.proxyHostLoadError'))
    } finally {
      loading.value = false
    }
  }

  const saving = ref<NPMMonitoringField | null>(null)
  // Bumped after a switch, so that its section reads the record again.
  const revisions = ref<Record<NPMMonitoringField, number>>({ uptime_monitoring_enabled: 0, ssl_monitoring_enabled: 0 })

  async function setTracking(field: NPMMonitoringField, value: boolean): Promise<void> {
    if (!host.value || saving.value) return
    saving.value = field
    try {
      host.value = await saveMonitoringFlag(host.value, field, value)
      revisions.value[field]++
    } catch (e: unknown) {
      addToast(getApiErrorMessage(e, i18n.global.t('npm.updateMonitoringError')), 'error')
    } finally {
      saving.value = null
    }
  }

  onMounted(() => { void load() })

  return {
    host,
    loading,
    error,
    saving,
    revisions,
    setTracking,
  }
}
