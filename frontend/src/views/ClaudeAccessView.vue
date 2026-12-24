<template>
  <div>
    <div class="page-header d-print-none mb-4">
      <h1 class="page-title">
        {{ t('claudeAccess.title') }}
      </h1>
      <div class="text-muted small mt-1">
        {{ t('claudeAccess.subtitle') }}
      </div>
    </div>
    <div
      v-if="error"
      class="alert alert-danger"
      role="alert"
    >
      {{ error }}
    </div>
    <div
      v-if="success"
      class="alert alert-success"
      role="status"
    >
      {{ success }}
    </div>
    <LoadingSkeleton
      v-if="loading && !access"
      variant="list"
    />
    <div
      v-else-if="access && !access.enabled"
      class="card"
    >
      <EmptyState
        :title="t('claudeAccess.disabledTitle')"
        :subtitle="t('claudeAccess.disabledHint')"
      />
    </div>
    <template v-else-if="access">
      <div class="card mb-3">
        <div class="card-body">
          <h2 class="card-title">
            {{ t('claudeAccess.connectTitle') }}
          </h2>
          <p class="text-secondary">
            {{ t('claudeAccess.connectHint') }}
          </p>
          <div class="input-group connector-url">
            <input
              type="text"
              class="form-control"
              readonly
              :value="access.connector_url"
              :aria-label="t('claudeAccess.connectorUrl')"
              data-test="connector-url"
            >
            <button
              type="button"
              class="btn"
              @click="copy"
            >
              {{ copied ? t('claudeAccess.copied') : t('claudeAccess.copy') }}
            </button>
          </div>
          <div
            v-if="!access.can_authorize || !access.has_mfa"
            class="alert alert-warning mt-3 mb-0"
            data-test="access-missing"
          >
            {{ access.can_authorize ? t('claudeAccess.needsMfa') : t('claudeAccess.needsRight') }}
            <router-link
              v-if="access.can_authorize"
              to="/account"
            >
              {{ t('claudeAccess.openAccount') }}
            </router-link>
            <router-link
              v-else-if="auth.isAdmin"
              to="/users"
            >
              {{ t('claudeAccess.openUsers') }}
            </router-link>
          </div>
        </div>
      </div>
      <div class="card">
        <div class="card-header">
          <h2 class="card-title">
            {{ t('claudeAccess.activeTitle') }}
          </h2>
        </div>
        <EmptyState
          v-if="!access.grants.length"
          :title="t('claudeAccess.noGrants')"
        />
        <div
          v-else
          class="list-group list-group-flush"
        >
          <div
            v-for="g in access.grants"
            :key="g.id"
            class="list-group-item"
            data-test="grant"
          >
            <div class="row align-items-center g-3">
              <div class="col-12 col-md">
                <div class="fw-medium">
                  {{ g.client_name }}
                  <span
                    v-if="endsSoon(g)"
                    class="badge bg-warning-lt text-warning ms-1"
                  >{{ t('claudeAccess.endsSoon') }}</span>
                </div>
                <div class="small text-secondary text-break">
                  {{ t('claudeAccess.authorizedBy', { user: g.username, host: g.redirect_host }) }}
                </div>
              </div>
              <div class="col-6 col-md-3">
                <div class="small text-secondary">
                  {{ t('claudeAccess.lastUse') }}
                </div>
                <div :title="g.last_used_ip">
                  {{ g.last_used_at ? formatRelativeTime(g.last_used_at) : t('common.never') }}
                </div>
              </div>
              <div class="col-6 col-md-3">
                <div class="small text-secondary">
                  {{ t('claudeAccess.endsOn') }}
                </div>
                <div :title="t('claudeAccess.idleHint', { date: day(g.idle_expires_at) })">
                  {{ day(g.expires_at) }}
                </div>
              </div>
              <div class="col-12 col-md-auto">
                <button
                  type="button"
                  class="btn btn-outline-danger"
                  :aria-label="t('claudeAccess.revokeAria', { client: g.client_name, user: g.username })"
                  @click="revoke(g)"
                >
                  {{ t('claudeAccess.revoke') }}
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../components/EmptyState.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import { useClaudeAccess } from '../composables/useClaudeAccess'
import { formatRelativeTime } from '../composables/useDateFormatter'
import { useAuthStore } from '../stores/auth'
import type { OAuthGrant } from '../types/generated'

const SOON_MS = 30 * 24 * 3600 * 1000

const { t, locale } = useI18n()
const auth = useAuthStore()
const { access, loading, error, success, load, revoke } = useClaudeAccess()

const day = (iso: string): string => new Date(iso).toLocaleDateString(locale.value, { dateStyle: 'long' })
const endsSoon = (g: OAuthGrant): boolean => new Date(g.expires_at).getTime() - Date.now() < SOON_MS

const copied = ref(false)
async function copy(): Promise<void> {
  try {
    await navigator.clipboard.writeText(access.value?.connector_url ?? '')
    copied.value = true
  } catch {
    copied.value = false // the field stays selectable
  }
}

onMounted(() => void load())
</script>

<style scoped>
.connector-url {
  max-width: 36rem;
}
</style>
