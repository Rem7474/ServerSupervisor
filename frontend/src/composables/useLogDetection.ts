import { computed, ref } from 'vue'
import api from '../api'
import { getApiErrorMessage } from '../api/client'
import type { LogDetectionRule, LogDetectionRuleInput, LogIngestStatus } from '../types/logs'

export function emptyRuleForm(): LogDetectionRuleInput {
  return { key: '', name: '', description: '', query: '', window_seconds: 300, enabled: true }
}

/**
 * Admin view of centralized logs: ingestion status plus the log detection
 * rules. A 404 on the status call means the server runs with logs disabled.
 */
export function useLogDetection(fallbackError = 'Error') {
  const status = ref<LogIngestStatus | null>(null)
  const rules = ref<LogDetectionRule[]>([])
  const loading = ref(false)
  const disabled = ref(false)
  const error = ref('')
  const editingKey = ref<string | null>(null)
  const form = ref<LogDetectionRuleInput>(emptyRuleForm())
  const showForm = ref(false)
  const saving = ref(false)

  const totalLines = computed(() => (status.value?.hosts ?? []).reduce((n, h) => n + h.lines, 0))

  async function load(): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      status.value = (await api.getLogsStatus()).data
      rules.value = (await api.getLogDetectionRules()).data ?? []
      disabled.value = false
    } catch (e: unknown) {
      const code = (e as { response?: { status?: number } }).response?.status
      if (code === 404) disabled.value = true
      else error.value = getApiErrorMessage(e, fallbackError)
    } finally {
      loading.value = false
    }
  }

  function openCreate(): void {
    editingKey.value = null
    form.value = emptyRuleForm()
    showForm.value = true
  }

  function openEdit(rule: LogDetectionRule): void {
    editingKey.value = rule.key
    form.value = {
      key: rule.key, name: rule.name, description: rule.description,
      query: rule.query, window_seconds: rule.window_seconds, enabled: rule.enabled,
    }
    showForm.value = true
  }

  function cancel(): void {
    showForm.value = false
    error.value = ''
  }

  async function save(): Promise<void> {
    saving.value = true
    error.value = ''
    try {
      if (editingKey.value) await api.updateLogDetectionRule(editingKey.value, form.value)
      else await api.createLogDetectionRule(form.value)
      showForm.value = false
      await load()
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e, fallbackError)
    } finally {
      saving.value = false
    }
  }

  async function toggle(rule: LogDetectionRule): Promise<void> {
    error.value = ''
    try {
      await api.updateLogDetectionRule(rule.key, {
        key: rule.key, name: rule.name, description: rule.description,
        query: rule.query, window_seconds: rule.window_seconds, enabled: !rule.enabled,
      })
      await load()
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e, fallbackError)
    }
  }

  async function remove(rule: LogDetectionRule): Promise<void> {
    error.value = ''
    try {
      await api.deleteLogDetectionRule(rule.key)
      await load()
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e, fallbackError)
    }
  }

  return {
    status, rules, loading, disabled, error, form, showForm, editingKey, saving, totalLines,
    load, openCreate, openEdit, cancel, save, toggle, remove,
  }
}
