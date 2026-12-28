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
              {{ t('mcp.returning') }}
            </h1>
            <p class="text-secondary mb-0">
              {{ t('mcp.returningHint') }}
            </p>
          </div>
          <div
            v-else-if="!request"
            class="text-center"
          >
            <h1 class="h2">
              {{ t('mcp.requestUnavailable') }}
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
              {{ t('mcp.backHome') }}
            </router-link>
          </div>
          <template v-else>
            <div class="text-center mb-4">
              <span class="avatar avatar-lg bg-primary-lt text-primary mb-3">
                <IconPlugConnected :size="32" />
              </span>
              <h1 class="h2 mb-1">
                {{ t(asksWrite ? 'mcp.questionAccess' : 'mcp.question', { client: request.client_name }) }}
              </h1>
              <p class="text-secondary mb-0">
                {{ t('mcp.signedInAs', { user: auth.username }) }}
              </p>
            </div>

            <fieldset
              v-for="group in groups"
              :key="group.title"
              class="mb-3"
              :disabled="busy"
              :data-test="group.test"
            >
              <legend class="form-label">
                {{ group.title }}
              </legend>
              <label
                v-for="s in group.scopes"
                :key="s"
                class="form-check"
              >
                <input
                  type="checkbox"
                  class="form-check-input"
                  :value="s"
                  :checked="accepted.includes(s)"
                  @change="toggle(s, ($event.target as HTMLInputElement).checked)"
                >
                <span class="form-check-label text-break">{{ scope.name(s) }}</span>
                <span class="form-check-description">{{ scope.hint(s) }}</span>
              </label>
            </fieldset>

            <ul class="list-unstyled consent-list mb-4">
              <li>
                <IconServer
                  :size="20"
                  class="text-success flex-shrink-0"
                />
                <span data-test="consent-hosts">
                  <template v-if="request.all_hosts">{{ t('mcp.allHosts') }}</template>
                  <template v-else-if="!request.host_names.length">{{ t('mcp.noHosts') }}</template>
                  <template v-else>{{ t('mcp.someHosts', request.host_names.length) }}
                    <span class="d-block small text-secondary text-break">{{ request.host_names.join(', ') }}</span>
                  </template>
                </span>
              </li>
              <li>
                <IconLock
                  :size="20"
                  class="text-secondary flex-shrink-0"
                />
                <span data-test="consent-limits">{{ t(asksWrite ? 'mcp.cannotActButWrite' : 'mcp.cannotAct') }}</span>
              </li>
            </ul>

            <dl class="datagrid consent-details mb-4">
              <div class="datagrid-item">
                <dt class="datagrid-title">
                  {{ t('mcp.client') }}
                </dt>
                <dd class="datagrid-content text-break">
                  {{ request.client_name }}
                  <span
                    v-if="!request.client_host"
                    class="badge bg-warning-lt text-warning ms-1"
                    data-test="consent-unverified"
                  >{{ t('mcp.selfDeclared') }}</span>
                  <span class="d-block small text-secondary">{{ request.client_id }}</span>
                </dd>
              </div>
              <div class="datagrid-item">
                <dt class="datagrid-title">
                  {{ t('mcp.returnsTo') }}
                </dt>
                <dd
                  class="datagrid-content text-break"
                  data-test="consent-host"
                >
                  {{ request.redirect_host }}
                </dd>
              </div>
            </dl>

            <div
              class="alert mb-4"
              :class="request.client_host && !request.loopback ? 'alert-info' : 'alert-warning'"
              data-test="consent-warning"
            >
              {{ warning }}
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
              {{ request.allowed ? t('mcp.needsMfa') : t('mcp.needsRight') }}
              <router-link
                v-if="request.allowed"
                to="/account"
              >
                {{ t('mcp.openAccount') }}
              </router-link>
            </div>

            <form
              v-if="canApprove && request.mfa.totp"
              @submit.prevent="approveWithCode"
            >
              <label
                :for="`${uid}-code`"
                class="form-label"
              >{{ t('mcp.codeLabel') }}</label>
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
                :disabled="busy || !code.trim() || !accepted.length"
                data-test="consent-approve"
              >
                {{ t('mcp.approve') }}
              </button>
            </form>
            <button
              v-if="canApprove && canUseKey"
              type="button"
              class="btn w-100 mt-2"
              :class="{ 'btn-primary': !request.mfa.totp }"
              :disabled="busy || !accepted.length"
              data-test="consent-key"
              @click="approveWithKey"
            >
              <IconKey
                :size="16"
                class="icon me-1"
              />
              {{ t('mcp.approveWithKey') }}
            </button>
            <button
              type="button"
              class="btn btn-ghost-secondary w-100 mt-2"
              :disabled="busy"
              data-test="consent-deny"
              @click="deny"
            >
              {{ t('mcp.deny') }}
            </button>
          </template>
        </div>
      </div>
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { IconKey, IconLock, IconPlugConnected, IconServer } from '@tabler/icons-vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { useConsent } from '../lib/useConsent'
import { readScopes, writeScopes } from '../lib/scopes'
import { useScopeText } from '../lib/useScopeText'
import { useAuthStore } from '../../../stores/auth'

const uid = useId()
const { t } = useI18n()
const auth = useAuthStore()
const route = useRoute()

const {
  request, loading, loadError, error, code, accepted, busy, done, canUseKey, canApprove,
  load, toggle, approveWithCode, approveWithKey, deny,
} = useConsent(String(route.query.request ?? ''), (url) => window.location.assign(url))

const scope = useScopeText()
const asksWrite = computed(() => writeScopes(request.value?.scope ?? '').length > 0)
const groups = computed(() => [
  { test: 'consent-read', title: t('mcp.rights'), scopes: readScopes(request.value?.scope ?? '') },
  { test: 'consent-write', title: t('mcp.writeRights'), scopes: writeScopes(request.value?.scope ?? '') },
].filter((group) => group.scopes.length))

const warning = computed(() => {
  const r = request.value
  if (!r) return ''
  if (r.loopback) return t('mcp.loopbackWarning', { host: r.redirect_host })
  return r.client_host
    ? t('mcp.originWarning', { host: r.client_host })
    : t('mcp.unverifiedWarning', { client: r.client_name, host: r.redirect_host })
})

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
