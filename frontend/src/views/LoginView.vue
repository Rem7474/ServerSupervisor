<template>
  <div class="page page-center">
    <div class="container container-tight py-4">
      <div class="text-center mb-4">
        <span class="h1">ServerSupervisor</span>
        <div class="text-secondary">
          {{ t('auth.subtitle') }}
        </div>
        <!-- The app shell's picker is behind auth, so this is the only place a
             user whose browser language is neither FR nor EN can switch. -->
        <div class="d-flex justify-content-center mt-3">
          <LocaleSwitcher />
        </div>
      </div>

      <form
        class="card card-md"
        @submit.prevent="handleLogin"
      >
        <div class="card-body">
          <h1 class="card-title text-center mb-4 h2">
            {{ t('auth.signIn') }}
          </h1>

          <!-- OIDC / SSO Button -->
          <div
            v-if="oidcStatus?.enabled"
            class="mb-3"
          >
            <button
              type="button"
              class="btn btn-primary w-100 d-flex align-items-center justify-content-center gap-2"
              @click="loginWithOIDC"
            >
              <IconKey :size="16" />
              <span>{{ t('auth.signInWithProvider', { provider: oidcStatus.display_name || 'SSO / OpenID Connect' }) }}</span>
            </button>
          </div>

          <div
            v-if="oidcStatus?.enabled && oidcStatus?.allow_local_login"
            class="hr-text my-3"
          >
            {{ t('auth.orLocalCredentials') }}
          </div>

          <div v-if="!oidcStatus?.enabled || oidcStatus?.allow_local_login">
            <div class="mb-3">
              <label
                :for="`${uid}-1`"
                class="form-label"
              >{{ t('common.user') }}</label>
              <input
                :id="`${uid}-1`"
                ref="usernameInput"
                v-model="username"
                type="text"
                class="form-control"
                placeholder="admin"
                name="username"
                autocomplete="username webauthn"
                required
                :disabled="loading || needsMFA"
                autocapitalize="none"
                autocorrect="off"
                spellcheck="false"
                enterkeyhint="next"
              >
            </div>
            <div class="mb-3">
              <label
                :for="`${uid}-2`"
                class="form-label"
              >{{ t('auth.password') }}</label>
              <input
                :id="`${uid}-2`"
                v-model="password"
                type="password"
                class="form-control"
                placeholder="••••••••"
                name="password"
                autocomplete="current-password"
                enterkeyhint="go"
                required
                :disabled="loading || needsMFA"
              >
            </div>
          </div>

          <Transition name="slide-down">
            <div
              v-if="needsMFA"
              class="mb-3"
            >
              <label
                v-if="mfaMethods?.totp"
                :for="`${uid}-3`"
                class="form-label"
              >{{ t('auth.totpCode') }}</label>
              <input
                v-if="mfaMethods?.totp"
                :id="`${uid}-3`"
                ref="totpInput"
                v-model="totpCode"
                type="text"
                class="form-control"
                placeholder="123456"
                inputmode="numeric"
                maxlength="6"
                autocomplete="one-time-code"
                required
              >
              <div
                v-if="mfaMethods?.totp"
                class="text-secondary small mt-1"
              >
                {{ t('auth.totpHint') }}
              </div>

              <div
                v-if="mfaMethods?.totp && mfaMethods?.webauthn"
                class="text-secondary small text-center my-2"
              >
                {{ t('auth.or') }}
              </div>

              <button
                v-if="mfaMethods?.webauthn && webauthnAvailable"
                type="button"
                class="btn btn-outline-primary w-100"
                :disabled="webauthnLoading"
                @click="loginWithWebAuthn"
              >
                <span
                  v-if="webauthnLoading"
                  class="spinner-border spinner-border-sm me-2"
                  aria-hidden="true"
                />
                {{ webauthnLoading ? t('auth.verifying') : t('auth.useSecurityKey') }}
              </button>
              <div
                v-if="mfaMethods?.webauthn && (webauthnLoading || !webauthnAvailable)"
                class="text-secondary small text-center mt-2"
                role="status"
              >
                {{ webauthnAvailable ? t('auth.securityKeyPrompt') : t('auth.securityKeyUnsupported') }}
              </div>
            </div>
          </Transition>

          <div
            v-if="error"
            class="alert alert-danger"
            role="alert"
          >
            {{ error }}
          </div>

          <div
            v-if="(!oidcStatus?.enabled || oidcStatus?.allow_local_login) && (!needsMFA || mfaMethods?.totp)"
            class="form-footer"
          >
            <button
              type="submit"
              class="btn btn-primary w-100"
              :disabled="loading || webauthnLoading"
            >
              <span
                v-if="loading"
                class="spinner-border spinner-border-sm me-2"
                aria-hidden="true"
              />
              {{ loading ? t('auth.signingIn') : (needsMFA ? t('auth.verifyCode') : t('auth.signIn')) }}
            </button>
          </div>
        </div>
      </form>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, watch, nextTick, onMounted, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconKey } from '@tabler/icons-vue'
import { useLogin } from '../composables/useLogin'
import LocaleSwitcher from '../components/LocaleSwitcher.vue'

const uid = useId()

const { t } = useI18n()

const {
  username,
  password,
  error,
  loading,
  needsMFA,
  totpCode,
  totpFocusRequest,
  mfaMethods,
  webauthnAvailable,
  webauthnLoading,
  oidcStatus,
  loginWithOIDC,
  handleLogin,
  loginWithWebAuthn,
} = useLogin()

const usernameInput = ref<HTMLInputElement | null>(null)
const totpInput = ref<HTMLInputElement | null>(null)

onMounted(() => {
  usernameInput.value?.focus()
})

watch(totpFocusRequest, async () => {
  await nextTick()
  totpInput.value?.focus()
})
</script>

<style scoped>
.slide-down-enter-active,
.slide-down-leave-active {
  transition: all 0.25s ease;
}
.slide-down-enter-from,
.slide-down-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}
</style>
