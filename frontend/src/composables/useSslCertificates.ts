import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import api from '../api'
import { npmApi } from '../api/npm'
import type { SSLCertificate } from '../types/ssl'
import { useConfirmDialog } from './useConfirmDialog'
import dayjs from '../utils/dayjs'
import { getApiErrorMessage } from '../api/client'
import { sslDaysClass } from '../utils/statusClasses'
import { certHasIssue } from '../utils/monitoringRows'
import { useAutoRefresh } from './useAutoRefresh'

type SSLCert = SSLCertificate

export interface CertForm {
  id: string
  name: string
  host: string
  port: number
  server_name: string
  enabled: boolean
}

const REFRESH_SEC = 30

export function useSslCertificates() {
  const { t } = useI18n()
  const dialog = useConfirmDialog()

  const { autoRefresh, lastUpdatedAt } = useAutoRefresh(() => fetchCerts(), { intervalSec: REFRESH_SEC })
  const error = ref('')

  const certs = ref<SSLCert[]>([])
  const loadingCerts = ref(false)
  const checkingCertId = ref('')

  const expiringCount = computed(() => certs.value.filter(certHasIssue).length)

  function formatDate(ts: string | undefined | null): string {
    return ts ? dayjs(ts).format('YYYY-MM-DD') : '—'
  }

  function shortIssuer(s: string | undefined): string {
    if (!s) return ''
    const cn = /CN=([^,]+)/.exec(s)
    return cn ? cn[1] : s.split(',')[0]
  }

  function daysLabel(d: number | null | undefined): string {
    if (d == null) return t('monitoring.sslCertStatusUnknown')
    if (d < 0) return t('monitoring.sslDaysExpiredWithCount', { days: Math.abs(d) })
    return `${d}${t('common.dayUnitShort')}`
  }

  function certLabel(c: SSLCert): string {
    return c.enabled ? daysLabel(c.days_remaining) : t('monitoring.pausedLabel')
  }

  function certBadge(c: SSLCert): string {
    return sslDaysClass(c.enabled ? c.days_remaining : null)
  }

  async function fetchCerts(): Promise<void> {
    loadingCerts.value = true
    try {
      const { data } = await api.getSSLCertificates()
      certs.value = data?.certificates || []
      lastUpdatedAt.value = new Date()
      error.value = ''
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e, t('monitoring.sslLoadCertsError'))
    } finally {
      loadingCerts.value = false
    }
  }

  async function checkCertNow(c: SSLCert): Promise<void> {
    checkingCertId.value = c.id
    try {
      await api.checkSSLCertificateNow(c.id)
      await fetchCerts()
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e, t('monitoring.checkFailedError'))
    } finally {
      checkingCertId.value = ''
    }
  }

  // cert form
  const certModalOpen = ref(false)
  const savingCert = ref(false)
  const certFormError = ref('')
  const certForm = ref<CertForm>(emptyCertForm())

  function emptyCertForm(): CertForm {
    return { id: '', name: '', host: '', port: 443, server_name: '', enabled: true }
  }

  function openCreateCert(): void {
    certForm.value = emptyCertForm()
    certFormError.value = ''
    certModalOpen.value = true
  }

  function openEditCert(c: SSLCert): void {
    certForm.value = { id: c.id, name: c.name, host: c.host, port: c.port,
      server_name: c.server_name || '', enabled: c.enabled }
    certFormError.value = ''
    certModalOpen.value = true
  }

  function closeCertModal(): void {
    certModalOpen.value = false
    savingCert.value = false
  }

  async function saveCert(): Promise<void> {
    savingCert.value = true
    certFormError.value = ''
    try {
      const { id: _id, ...body } = certForm.value
      if (certForm.value.id) {
        await api.updateSSLCertificate(certForm.value.id, body)
      } else {
        await api.createSSLCertificate(body)
      }
      closeCertModal()
      await fetchCerts()
    } catch (e: unknown) {
      certFormError.value = getApiErrorMessage(e, t('monitoring.saveErrorGeneric'))
    } finally {
      savingCert.value = false
    }
  }

  async function confirmDeleteCert(c: SSLCert): Promise<void> {
    // See the identical guard+unification in useUptimeProbes.ts's
    // confirmDeleteProbe — same ON DELETE SET NULL desync risk against
    // npm_proxy_hosts, same fix: flip the NPM-side flag off as part of the
    // same action instead of leaving a second manual step in NPM.
    const ok = await dialog.confirm({
      title: t('monitoring.deleteCertConfirmTitle'),
      message: c.npm_proxy_host_id
        ? t('monitoring.deleteCertConfirmMessageNpm', { name: c.name, domain: c.npm_proxy_host_domain })
        : t('monitoring.deleteCertConfirmMessagePlain', { name: c.name }),
      okLabel: t('monitoring.deleteButton'),
      destructive: true,
    })
    if (!ok) return
    try {
      if (c.npm_proxy_host_id) {
        await npmApi.updateProxyHost(c.npm_proxy_host_id, { ssl_monitoring_enabled: false })
      }
      await api.deleteSSLCertificate(c.id)
      await fetchCerts()
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e, t('monitoring.deleteFailedError'))
    }
  }

  onMounted(() => { void fetchCerts() })

  return {
    REFRESH_SEC,
    autoRefresh,
    lastUpdatedAt,
    error,
    certs,
    loadingCerts,
    checkingCertId,
    expiringCount,
    formatDate,
    shortIssuer,
    certLabel,
    certBadge,
    checkCertNow,
    certModalOpen,
    savingCert,
    certFormError,
    certForm,
    openCreateCert,
    openEditCert,
    closeCertModal,
    saveCert,
    confirmDeleteCert,
  }
}
