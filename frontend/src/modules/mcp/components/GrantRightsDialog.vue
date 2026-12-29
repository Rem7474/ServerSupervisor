<template>
  <template v-if="grant">
    <div
      ref="modalRef"
      class="modal modal-blur fade show d-block"
      tabindex="-1"
      role="dialog"
      aria-modal="true"
      :aria-labelledby="`${uid}-title`"
    >
      <form
        class="modal-dialog modal-dialog-centered modal-dialog-scrollable modal-fullscreen-sm-down"
        @submit.prevent="save"
      >
        <div class="modal-content">
          <div class="modal-header">
            <h2
              :id="`${uid}-title`"
              class="modal-title text-break"
            >
              {{ t('mcp.rightsTitle', { client: grant.client_name }) }}
            </h2>
            <button
              type="button"
              class="btn-close"
              :aria-label="t('common.close')"
              :disabled="busy"
              @click="close"
            />
          </div>
          <div class="modal-body">
            <p class="text-secondary text-break">
              {{ t('mcp.authorizedBy', { user: grant.username, host: grant.redirect_host }) }}
            </p>
            <p
              v-if="othersAccess"
              data-test="rights-remove-only"
            >
              {{ t('mcp.rightsRemoveOnly', { user: grant.username }) }}
            </p>

            <ScopeChoices
              v-model:accepted="accepted"
              :offered="grant.choices.join(' ')"
              :disabled="busy"
            />

            <div
              v-if="!accepted.length"
              class="alert alert-warning mb-0"
              role="status"
              data-test="rights-empty"
            >
              {{ t('mcp.rightsKeepOne') }}
            </div>

            <div
              v-if="adding"
              class="border-top pt-3"
              data-test="rights-factor"
            >
              <div
                v-if="!hasFactor"
                class="alert alert-warning mb-0"
              >
                {{ t('mcp.needsMfa') }}
                <router-link to="/account?tab=logins">
                  {{ t('mcp.openAccount') }}
                </router-link>
              </div>
              <template v-else>
                <p class="mb-2">
                  {{ t('mcp.rightsConfirm') }}
                </p>
                <template v-if="mfa?.totp">
                  <label
                    :for="`${uid}-code`"
                    class="form-label"
                  >{{ t('mcp.codeLabel') }}</label>
                  <input
                    :id="`${uid}-code`"
                    v-model="code"
                    type="text"
                    name="otp"
                    class="form-control text-center"
                    autocomplete="one-time-code"
                    autocapitalize="none"
                    spellcheck="false"
                    maxlength="20"
                    required
                    :disabled="busy"
                  >
                </template>
                <button
                  v-if="canUseKey"
                  type="button"
                  class="btn w-100 mt-2"
                  :disabled="!canSave"
                  data-test="rights-key"
                  @click="saveWithKey"
                >
                  <IconKey
                    :size="16"
                    class="icon me-1"
                  />
                  {{ t('mcp.saveWithKey') }}
                </button>
              </template>
            </div>

            <div
              v-if="error"
              class="alert alert-danger mt-3 mb-0"
              role="alert"
            >
              {{ error }}
            </div>
          </div>
          <div class="modal-footer">
            <button
              type="button"
              class="btn"
              :disabled="busy"
              @click="close"
            >
              {{ t('common.cancel') }}
            </button>
            <button
              v-if="!adding || mfa?.totp"
              type="submit"
              class="btn btn-primary"
              :disabled="!canSave || (adding && !code.trim())"
              data-test="rights-save"
            >
              {{ t('common.save') }}
            </button>
          </div>
        </div>
      </form>
    </div>
    <div class="modal-backdrop fade show" />
  </template>
</template>

<script setup lang="ts">
import { ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconKey } from '@tabler/icons-vue'
import { useModalChrome } from '../../../composables/useModalChrome'
import type { OAuthGrant } from '../../../types/generated'
import { useGrantRights } from '../lib/useGrantRights'
import ScopeChoices from './ScopeChoices.vue'

const props = defineProps<{
  /** The access to change; none while the dialog is closed. */
  opened: OAuthGrant | null
}>()
const emit = defineEmits<{ close: []; saved: [OAuthGrant]; gone: [string] }>()

const uid = useId()
const { t } = useI18n()
const {
  grant, accepted, code, error, busy, adding, othersAccess, mfa, canUseKey, hasFactor, canSave, save, saveWithKey, close,
} = useGrantRights(() => props.opened, {
  close: () => emit('close'),
  saved: (g) => emit('saved', g),
  gone: (message) => emit('gone', message),
})

const modalRef = ref<HTMLElement | null>(null)
useModalChrome(modalRef, () => !!props.opened, { onClose: close, autoFocus: 'first' })
</script>
