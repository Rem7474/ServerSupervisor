<template>
  <div class="page page-center">
    <main class="container container-tight py-4">
      <div class="text-center mb-4">
        <span class="h1">ServerSupervisor</span>
      </div>
      <div class="card card-md">
        <div class="card-body">
          <LoadingSkeleton
            v-if="loading"
            variant="list"
          />
          <div
            v-else-if="done"
            class="text-center py-4"
            role="status"
            data-test="consent-done"
          >
            <h1 class="h2">
              {{ t('claudeAccess.returning') }}
            </h1>
            <p class="text-secondary mb-0">
              {{ t('claudeAccess.returningHint') }}
            </p>
          </div>
          <div
            v-else-if="!request"
            class="text-center"
          >
            <h1 class="h2">
              {{ t('claudeAccess.requestUnavailable') }}
            </h1>
            <p
              class="text-secondary"
              role="alert"
            >
              {{ loadError }}
            </p>
            <router-link
              to="/"
              class="btn"
            >
              {{ t('claudeAccess.backHome') }}
            </router-link>
          </div>
          <template v-else>
            <div class="text-center mb-4">
              <span class="avatar avatar-lg bg-primary-lt text-primary mb-3">
                <IconPlugConnected :size="32" />
              </span>
              <h1 class="h2 mb-1">
                {{ t('claudeAccess.question', { client: request.client_name }) }}
              </h1>
              <p class="text-secondary mb-0">
                {{ t('claudeAccess.signedInAs', { user: auth.username }) }}
              </p>
            </div>

            <ul class="list-unstyled consent-list mb-4">
              <li>
                <IconEye
                  :size="20"
                  class="text-success flex-shrink-0"
                />
                <span>{{ t('claudeAccess.canRead') }}</span>
              </li>
              <li>
                <IconServer
                  :size="20"
                  class="text-success flex-shrink-0"
                />
                <span data-test="consent-hosts">
                  <template v-if="request.all_hosts">{{ t('claudeAccess.allHosts') }}</template>
                  <template v-else-if="!request.host_names.length">{{ t('claudeAccess.noHosts') }}</template>
                  <template v-else>{{ t('claudeAccess.someHosts', request.host_names.length) }}
                    <span class="d-block small text-secondary text-break">{{ request.host_names.join(', ') }}</span>
                  </template>
                </span>
              </li>
              <li>
                <IconLock
                  :size="20"
                  class="text-secondary flex-shrink-0"
                />
                <span>{{ t('claudeAccess.cannotAct') }}</span>
              </li>
            </ul>

            <dl class="datagrid consent-details mb-4">
              <div class="datagrid-item">
                <dt class="datagrid-title">
                  {{ t('claudeAccess.client') }}
                </dt>
                <dd class="datagrid-content text-break">
                  {{ request.client_name }}
                  <span class="d-block small text-secondary">{{ request.client_id }}</span>
                </dd>
              </div>
              <div class="datagrid-item">
                <dt class="datagrid-title">
                  {{ t('claudeAccess.returnsTo') }}
                </dt>
                <dd
                  class="datagrid-content text-break"
                  data-test="consent-host"
                >
                  {{ request.redirect_host }}
                </dd>
              </div>
              <div class="datagrid-item">
                <dt class="datagrid-title">
                  {{ t('claudeAccess.right') }}
                </dt>
                <dd class="datagrid-content">
                  <code>{{ request.scope }}</code>
                </dd>
              </div>
            </dl>

            <div
              class="alert mb-4"
              :class="request.loopback ? 'alert-warning' : 'alert-info'"
              data-test="consent-warning"
            >
              {{ request.loopback ? t('claudeAccess.loopbackWarning') : t('claudeAccess.originWarning') }}
            </div>

            <div
              v-if="error"
              class="alert alert-danger"
              role="alert"
            >
              {{ error }}
            </div>

            <div
              v-if="!canApprove"
              class="alert alert-danger"
              role="alert"
              data-test="consent-blocked"
            >
              {{ request.allowed ? t('claudeAccess.needsMfa') : t('claudeAccess.needsRight') }}
              <router-link
                v-if="request.allowed"
                to="/account"
              >
                {{ t('claudeAccess.openAccount') }}
              </router-link>
            </div>

            <form
              v-if="canApprove && request.mfa.totp"
              @submit.prevent="approveWithCode"
            >
              <label
                :for="`${uid}-code`"
                class="form-label"
              >{{ t('claudeAccess.codeLabel') }}</label>
              <input
                :id="`${uid}-code`"
                v-model="code"
                type="text"
                name="otp"
                class="form-control form-control-lg text-center mb-3"
                autocomplete="one-time-code"
                autocapitalize="none"
                spellcheck="false"
                maxlength="20"
                required
                :disabled="busy"
              >
              <button
                type="submit"
                class="btn btn-primary w-100"
                :disabled="busy || !code.trim()"
                data-test="consent-approve"
              >
                {{ t('claudeAccess.approve') }}
              </button>
            </form>
            <button
              v-if="canApprove && canUseKey"
              type="button"
              class="btn w-100 mt-2"
              :class="{ 'btn-primary': !request.mfa.totp }"
              :disabled="busy"
              data-test="consent-key"
              @click="approveWithKey"
            >
              <IconKey
                :size="16"
                class="icon me-1"
              />
              {{ t('claudeAccess.approveWithKey') }}
            </button>
            <button
              type="button"
              class="btn btn-ghost-secondary w-100 mt-2"
              :disabled="busy"
              data-test="consent-deny"
              @click="deny"
            >
              {{ t('claudeAccess.deny') }}
            </button>
          </template>
        </div>
      </div>
    </main>
  </div>
</template>

<script setup lang="ts">
import { onMounted, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { IconEye, IconKey, IconLock, IconPlugConnected, IconServer } from '@tabler/icons-vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import { useConsent } from '../composables/useConsent'
import { useAuthStore } from '../stores/auth'

const uid = useId()
const { t } = useI18n()
const auth = useAuthStore()
const route = useRoute()

const {
  request, loading, loadError, error, code, busy, done, canUseKey, canApprove,
  load, approveWithCode, approveWithKey, deny,
} = useConsent(String(route.query.request ?? ''), (url) => window.location.assign(url))

onMounted(() => void load())
</script>

<style scoped>
.consent-list li {
  display: flex;
  gap: 0.75rem;
  padding: 0.375rem 0;
}

.consent-details {
  --tblr-datagrid-item-width: 100%;
}
</style>
