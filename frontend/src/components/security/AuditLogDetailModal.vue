<!-- What a journal row has no room for: the address it came from and its details. -->
<template>
  <template v-if="log">
    <div
      ref="modalRef"
      class="modal modal-blur fade show d-block"
      tabindex="-1"
      role="dialog"
      aria-modal="true"
      :aria-label="t('account.auditDetailTitle')"
      @click.self="emit('close')"
    >
      <div class="modal-dialog modal-lg modal-dialog-centered modal-dialog-scrollable modal-fullscreen-sm-down">
        <div class="modal-content">
          <div class="modal-header">
            <h5 class="modal-title">
              {{ t('account.auditDetailTitle') }}
            </h5>
            <button
              type="button"
              class="btn-close"
              :aria-label="t('common.close')"
              @click="emit('close')"
            />
          </div>
          <div class="modal-body">
            <dl class="row mb-0">
              <template
                v-for="field in fields"
                :key="field.label"
              >
                <dt class="col-sm-3 text-secondary fw-normal">
                  {{ field.label }}
                </dt>
                <dd class="col-sm-9 text-break">
                  {{ field.value }}
                </dd>
              </template>
              <dt class="col-sm-3 text-secondary fw-normal">
                {{ t('common.status') }}
              </dt>
              <dd class="col-sm-9">
                <span :class="statusClass">{{ statusLabel }}</span>
              </dd>
            </dl>
            <template v-if="details">
              <div class="text-secondary mb-1">
                {{ t('account.auditDetailDetails') }}
              </div>
              <pre class="audit-details mb-0">{{ details }}</pre>
            </template>
          </div>
        </div>
      </div>
    </div>
    <div class="modal-backdrop fade show" />
  </template>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useModalChrome } from '../../composables/useModalChrome'
import { useDateFormatter } from '../../composables/useDateFormatter'
import type { AuditLog } from '../../types/generated'
import { auditActionLabel } from '../../utils/auditActions'

const props = defineProps<{
  log: AuditLog | null
  categoryLabel: string
  statusClass: string
  statusLabel: string
}>()
const emit = defineEmits<{ close: [] }>()

const { t } = useI18n()
const { formatLocaleDateTime: formatDate } = useDateFormatter()

const modalRef = ref<HTMLElement | null>(null)
useModalChrome(modalRef, () => !!props.log, { onClose: () => emit('close') })

const fields = computed(() => {
  const log = props.log
  if (!log) return []
  return [
    { label: t('account.dateColumn'), value: formatDate(log.created_at) },
    { label: t('account.actionColumn'), value: auditActionLabel(log.action) },
    { label: t('account.categoryColumn'), value: props.categoryLabel },
    { label: t('common.user'), value: log.username || '—' },
    { label: t('account.hostColumnLabel'), value: log.host_name || log.host_id || '—' },
    { label: t('account.auditDetailIp'), value: log.ip_address || '—' },
  ]
})

const details = computed(() => {
  const raw = props.log?.details ?? ''
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
})
</script>

<style scoped>
.audit-details {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
