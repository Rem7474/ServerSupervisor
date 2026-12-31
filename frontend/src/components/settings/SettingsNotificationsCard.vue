<template>
  <div class="card h-100">
    <div class="card-header">
      <h3 class="card-title">
        Notifications
      </h3>
    </div>
    <div class="card-body">
      <div class="mb-3">
        <label
          :for="`${uid}-1`"
          class="form-label"
        >URL ntfy.sh</label>
        <input
          :id="`${uid}-1`"
          v-model="form.ntfyUrl"
          type="text"
          class="form-control"
          placeholder="https://ntfy.sh/mon-topic"
          aria-describedby="ntfy-hint"
          autocapitalize="none"
          autocorrect="off"
          spellcheck="false"
          inputmode="url"
        >
        <div
          id="ntfy-hint"
          class="form-hint"
          style="display:none;"
        >
          {{ t('settings.ntfyHint') }}
        </div>
      </div>
      <div class="mb-0">
        <label
          :for="`${uid}-2`"
          class="form-label"
        >GitHub Token</label>
        <div class="input-group">
          <input
            :id="`${uid}-2`"
            v-model="form.githubToken"
            :type="showGitHubToken ? 'text' : 'password'"
            class="form-control"
            :placeholder="githubTokenConfigured ? '••••••••' : 'ghp_...'"
            autocomplete="new-password"
            aria-describedby="github-token-hint"
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
          >
          <button
            class="btn"
            type="button"
            @click="$emit('update:show-github-token', !showGitHubToken)"
          >
            {{ showGitHubToken ? t('settings.hide') : t('settings.show') }}
          </button>
        </div>
        <div
          id="github-token-hint"
          class="form-hint"
        >
          {{ t('settings.githubTokenHint') }}
        </div>
      </div>
    </div>
    <div class="card-footer d-flex align-items-center gap-2">
      <button
        v-if="authIsAdmin"
        type="button"
        class="btn btn-primary"
        :disabled="savingNotif"
        @click="$emit('save')"
      >
        {{ savingNotif ? t('common.saving') : t('common.save') }}
      </button>
      <button
        type="button"
        class="btn"
        :disabled="testingNtfy || !form.ntfyUrl"
        @click="$emit('test')"
      >
        {{ testingNtfy ? t('settings.testingShort') : t('settings.testNtfy') }}
      </button>
      <span
        v-if="notifSaveMsg"
        :class="['ms-auto small', notifSaveOk ? 'text-success' : 'text-danger']"
      >
        {{ notifSaveMsg }}
      </span>
      <span
        v-if="ntfyTestMessage"
        :class="['ms-auto small', ntfyTestSuccess ? 'text-success' : 'text-danger']"
      >
        {{ ntfyTestMessage }}
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'

const uid = useId()

const { t } = useI18n()

interface NotifForm {
  ntfyUrl: string
  githubToken: string
}

withDefaults(defineProps<{
  form: NotifForm
  authIsAdmin?: boolean
  showGitHubToken?: boolean
  githubTokenConfigured?: boolean
  savingNotif?: boolean
  notifSaveMsg?: string
  notifSaveOk?: boolean
  testingNtfy?: boolean
  ntfyTestMessage?: string
  ntfyTestSuccess?: boolean
}>(), {
  authIsAdmin: false,
  showGitHubToken: false,
  githubTokenConfigured: false,
  savingNotif: false,
  notifSaveMsg: '',
  notifSaveOk: false,
  testingNtfy: false,
  ntfyTestMessage: '',
  ntfyTestSuccess: false,
})

defineEmits<{
  (e: 'save'): void
  (e: 'test'): void
  (e: 'update:show-github-token', value: boolean): void
}>()
</script>
