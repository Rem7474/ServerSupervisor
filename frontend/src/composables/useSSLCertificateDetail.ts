import { ref, computed, onMounted, type Ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import api from '../api'
import { isApiAbort, getApiErrorMessage } from '../api/client'
import { useAbortSignal } from './useAbortSignal'
import type { SSLCertificate, SSLCertificateEvent } from '../types/ssl'
import dayjs from '../utils/dayjs'
import { sslDaysClass } from '../utils/statusClasses'
import { useAutoRefresh } from './useAutoRefresh'

type SSLCert = SSLCertificate

// certIdOverride mirrors useUptimeProbeDetail's probeIdOverride — lets
// MonitoringHostDetailView reuse this composable keyed by an id it already
// resolved (the NPM proxy host's linked cert) instead of route.params.id.
// autoRefreshOverride mirrors useUptimeProbeDetail's, letting that same page
// drive pause/resume from one shared control — standalone routes never pass
// it, so their behavior is unchanged.
export function useSSLCertificateDetail(certIdOverride?: string, autoRefreshOverride?: Ref<boolean>) {
  const { t } = useI18n()
  const route = useRoute()
  const certId = certIdOverride ?? (route.params.id as string)
  const signal = useAbortSignal()

  const cert = ref<SSLCert | null>(null)
  const events = ref<SSLCertificateEvent[]>([])
  const loading = ref(false)
  const loadingEvents = ref(false)
  const checking = ref(false)
  const error = ref('')
  const REFRESH_SEC = 60
  const { autoRefresh, lastUpdatedAt } = useAutoRefresh(() => fetchAll(), { intervalSec: REFRESH_SEC, enabled: autoRefreshOverride })

  function formatDate(ts: string | undefined | null): string {
    return ts ? dayjs(ts).format('YYYY-MM-DD') : '—'
  }

  function shortDN(s: string | undefined): string {
    if (!s) return ''
    const cn = /CN=([^,]+)/.exec(s)
    return cn ? cn[1] : s.split(',')[0]
  }

  function certDuration(from: string | undefined, to: string | undefined): string {
    if (!from || !to) return '—'
    const days = dayjs(to).diff(dayjs(from), 'day')
    if (days >= 365) return t('monitoring.sslCertDurationYears', { n: Math.round(days / 365 * 10) / 10 })
    return `${days}j`
  }

  const statusLabel = computed(() => {
    if (!cert.value) return ''
    if (!cert.value.enabled) return t('monitoring.pausedLabel')
    const d = cert.value.days_remaining
    if (d == null) return cert.value.last_error ? t('monitoring.sslCertStatusInvalid') : t('monitoring.sslCertStatusUnknown')
    if (d < 0) return t('monitoring.sslCertStatusExpired')
    if (cert.value.last_error) return t('monitoring.sslCertStatusInvalid')
    if (d <= 7) return t('monitoring.sslCertStatusCritical')
    if (d <= 30) return t('monitoring.sslCertStatusWarning')
    return t('monitoring.sslCertStatusValid')
  })

  const statusColor = computed(() => {
    if (!cert.value) return ''
    if (!cert.value.enabled) return 'text-secondary'
    if (cert.value.last_error) return 'text-danger'
    return sslDaysClass(cert.value.days_remaining, 'text')
  })

  const daysColor = computed(() => {
    if (!cert.value?.enabled) return ''
    return sslDaysClass(cert.value.days_remaining, 'text')
  })

  const daysLabel = computed(() => {
    if (!cert.value) return ''
    const d = cert.value.days_remaining
    if (d == null) return t('monitoring.sslCertStatusUnknown')
    if (d < 0) return t('monitoring.sslDaysExpiredWithCount', { days: Math.abs(d) })
    return t('monitoring.sslDaysRemaining', { count: d }, d)
  })

  async function fetchCert(): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      const { data } = await api.getSSLCertificate(certId, signal)
      cert.value = data
      lastUpdatedAt.value = new Date()
    } catch (e: unknown) {
      if (isApiAbort(e)) return
      error.value = getApiErrorMessage(e, t('monitoring.sslLoadCertError'))
    } finally {
      loading.value = false
    }
  }

  async function fetchEvents(): Promise<void> {
    loadingEvents.value = true
    try {
      const { data } = await api.getSSLCertificateHistory(certId, signal)
      events.value = data?.events || []
    } catch {
      // non-fatal — history may be empty
    } finally {
      loadingEvents.value = false
    }
  }

  async function fetchAll(): Promise<void> {
    await Promise.all([fetchCert(), fetchEvents()])
  }

  async function checkNow(): Promise<void> {
    if (checking.value) return
    checking.value = true
    error.value = ''
    try {
      const { data } = await api.checkSSLCertificateNow(certId)
      cert.value = data
      lastUpdatedAt.value = new Date()
      await fetchEvents()
    } catch (e: unknown) {
      if (isApiAbort(e)) return
      error.value = getApiErrorMessage(e, t('monitoring.checkFailedError'))
    } finally {
      checking.value = false
    }
  }

  onMounted(() => { void fetchAll() })

  return {
    cert,
    events,
    loading,
    loadingEvents,
    checking,
    error,
    autoRefresh,
    lastUpdatedAt,
    REFRESH_SEC,
    formatDate,
    shortDN,
    certDuration,
    statusLabel,
    statusColor,
    daysColor,
    daysLabel,
    checkNow,
  }
}
