<template>
  <div class="card mb-4">
    <div class="card-header">
      <h3 class="card-title">
        Email (SMTP)
      </h3>
    </div>
    <div class="card-body">
      <div class="row g-3">
        <div class="col-md-8">
          <label
            :for="`${uid}-1`"
            class="form-label"
          >{{ t('settings.smtpHost') }}</label>
          <input
            :id="`${uid}-1`"
            v-model="form.smtpHost"
            type="text"
            class="form-control"
            placeholder="mail.example.com"
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
            inputmode="url"
          >
        </div>
        <div class="col-md-4">
          <label
            :for="`${uid}-2`"
            class="form-label"
          >Port</label>
          <input
            :id="`${uid}-2`"
            v-model.number="form.smtpPort"
            type="number"
            class="form-control"
            placeholder="587"
          >
        </div>
        <div class="col-md-6">
          <label
            :for="`${uid}-3`"
            class="form-label"
          >{{ t('common.user') }}</label>
          <input
            :id="`${uid}-3`"
            v-model="form.smtpUser"
            type="text"
            class="form-control"
            placeholder="user@example.com"
            autocomplete="off"
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
          >
        </div>
        <div class="col-md-6">
          <label
            :for="`${uid}-4`"
            class="form-label"
          >{{ t('settings.password') }}</label>
          <div class="input-group">
            <input
              :id="`${uid}-4`"
              v-model="form.smtpPass"
              :type="showSmtpPass ? 'text' : 'password'"
              class="form-control"
              :placeholder="smtpPassConfigured ? '••••••••' : undefined"
              autocomplete="new-password"
            >
            <button
              class="btn"
              type="button"
              @click="$emit('update:show-smtp-pass', !showSmtpPass)"
            >
              {{ showSmtpPass ? t('settings.hide') : t('settings.show') }}
            </button>
          </div>
        </div>
        <div class="col-md-6">
          <label
            :for="`${uid}-5`"
            class="form-label"
          >{{ t('settings.sender') }}</label>
          <input
            :id="`${uid}-5`"
            v-model="form.smtpFrom"
            type="email"
            class="form-control"
            placeholder="no-reply@example.com"
          >
        </div>
        <div class="col-md-6">
          <label
            :for="`${uid}-6`"
            class="form-label"
          >{{ t('settings.recipient') }}</label>
          <input
            :id="`${uid}-6`"
            v-model="form.smtpTo"
            type="email"
            class="form-control"
            placeholder="admin@example.com"
            aria-describedby="smtp-to-hint"
          >
          <small
            id="smtp-to-hint"
            class="form-hint"
          >{{ t('settings.recipientHint') }}</small>
        </div>
        <div class="col-12">
          <label class="form-check">
            <input
              v-model="form.smtpTls"
              type="checkbox"
              class="form-check-input"
            >
            <span class="form-check-label">{{ t('settings.tlsStartTlsEnabled') }}</span>
          </label>
        </div>
      </div>
    </div>
    <div class="card-footer d-flex align-items-center gap-2">
      <button
        v-if="authIsAdmin"
        type="button"
        class="btn btn-primary"
        :disabled="savingSmtp"
        @click="$emit('save')"
      >
        {{ savingSmtp ? t('common.saving') : t('settings.saveSmtp') }}
      </button>
      <button
        type="button"
        class="btn"
        :disabled="testingSmtp || !form.smtpHost"
        @click="$emit('test')"
      >
        {{ testingSmtp ? t('settings.testInProgress') : t('settings.testConnection') }}
      </button>
      <span
        v-if="smtpSaveMsg"
        :class="['ms-auto small', smtpSaveOk ? 'text-success' : 'text-danger']"
      >
        {{ smtpSaveMsg }}
      </span>
      <span
        v-if="smtpTestMessage"
        :class="['ms-auto small', smtpTestSuccess ? 'text-success' : 'text-danger']"
      >
        {{ smtpTestMessage }}
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'

const uid = useId()

const { t } = useI18n()

interface SmtpForm {
  smtpHost: string
  smtpPort: number
  smtpUser: string
  smtpPass: string
  smtpFrom: string
  smtpTo: string
  smtpTls: boolean
}

withDefaults(defineProps<{
  form: SmtpForm
  authIsAdmin?: boolean
  showSmtpPass?: boolean
  smtpPassConfigured?: boolean
  savingSmtp?: boolean
  smtpSaveMsg?: string
  smtpSaveOk?: boolean
  testingSmtp?: boolean
  smtpTestMessage?: string
  smtpTestSuccess?: boolean
}>(), {
  authIsAdmin: false,
  showSmtpPass: false,
  smtpPassConfigured: false,
  savingSmtp: false,
  smtpSaveMsg: '',
  smtpSaveOk: false,
  testingSmtp: false,
  smtpTestMessage: '',
  smtpTestSuccess: false,
})

defineEmits<{
  (e: 'save'): void
  (e: 'test'): void
  (e: 'update:show-smtp-pass', value: boolean): void
}>()
</script>
