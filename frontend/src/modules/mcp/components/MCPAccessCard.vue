<template>
  <div class="card mb-4">
    <div class="card-header">
      <div>
        <h3 class="card-title mb-0">
          {{ t('mcp.title') }}
        </h3>
        <div class="text-secondary small">
          {{ t('mcp.subtitle') }}
        </div>
      </div>
    </div>
    <div
      v-if="loadError || message"
      class="alert m-3 mb-0"
      :class="loadError || !message?.ok ? 'alert-danger' : 'alert-success'"
      :role="loadError || !message?.ok ? 'alert' : 'status'"
    >
      {{ loadError || message?.text }}
    </div>
    <LoadingSkeleton
      v-if="loading"
      variant="list"
    />
    <div
      v-else-if="access && !access.enabled"
      class="text-center pb-4"
    >
      <EmptyState
        :icon="IconPlugConnected"
        class="pb-3"
        :title="t('mcp.disabledTitle')"
        :subtitle="t('mcp.disabledHint')"
      />
      <a
        :href="MCP_DOC_URL"
        target="_blank"
        rel="noopener noreferrer"
      >{{ t('mcp.disabledLink') }}</a>
    </div>
    <template v-else-if="access">
      <div class="card-body">
        <label
          class="form-label"
          :for="`${uid}-url`"
        >{{ t('mcp.serverUrl') }}</label>
        <div class="input-group connector-url">
          <input
            :id="`${uid}-url`"
            type="text"
            class="form-control font-monospace"
            readonly
            :value="access.connector_url"
            data-test="connector-url"
          >
          <CopyButton
            :text="access.connector_url"
            class="border"
          />
        </div>
        <div class="form-hint mt-2">
          {{ t('mcp.connectHint') }}
        </div>
        <div
          v-if="!access.can_authorize || !access.has_mfa"
          class="alert alert-warning mt-3 mb-0"
          data-test="access-missing"
        >
          {{ access.can_authorize ? t('mcp.needsMfa') : t('mcp.needsRight') }}
          <router-link
            v-if="access.can_authorize"
            to="/account?tab=logins"
          >
            {{ t('mcp.openAccount') }}
          </router-link>
          <router-link
            v-else-if="can('users.manage')"
            to="/users"
          >
            {{ t('mcp.openUsers') }}
          </router-link>
        </div>
      </div>
      <div
        v-if="!grants.length"
        class="card-body border-top text-secondary"
        data-test="no-grants"
      >
        {{ t('mcp.noGrants') }}
      </div>
      <div
        v-else
        class="list-group list-group-flush border-top"
      >
        <div
          v-for="g in grants"
          :key="g.id"
          class="list-group-item"
          data-test="grant"
        >
          <div class="row align-items-center g-3">
            <div class="col-12 col-xl">
              <div class="fw-medium text-break">
                {{ g.client_name }}
                <span
                  v-if="endsSoon(g)"
                  class="badge bg-warning-lt text-warning ms-1"
                >{{ t('mcp.endsSoon') }}</span>
              </div>
              <div class="small text-secondary text-break">
                {{ t('mcp.authorizedBy', { user: g.username, host: g.redirect_host }) }}
              </div>
              <div
                class="small text-secondary text-break"
                data-test="grant-rights"
              >
                {{ t('mcp.reads', { rights: rights(readScopes(g.scope)) }) }}
              </div>
              <div
                v-if="writeScopes(g.scope).length"
                class="small text-break"
                data-test="grant-writes"
              >
                {{ t('mcp.writes', { rights: rights(writeScopes(g.scope)) }) }}
              </div>
            </div>
            <div class="col-6 col-md-3">
              <div class="small text-secondary">
                {{ t('mcp.lastUse') }}
              </div>
              <div :title="g.last_used_ip">
                {{ g.last_used_at ? formatRelativeTime(g.last_used_at) : t('common.never') }}
              </div>
            </div>
            <div class="col-6 col-md-3">
              <div class="small text-secondary">
                {{ t('mcp.endsOn') }}
              </div>
              <div :title="t('mcp.idleHint', { date: day(g.idle_expires_at) })">
                {{ day(g.expires_at) }}
              </div>
            </div>
            <div class="col-12 col-md-auto d-flex flex-wrap flex-xl-column gap-2">
              <button
                type="button"
                class="btn btn-sm"
                :aria-label="t('mcp.editRightsAria', { client: g.client_name, user: g.username })"
                data-test="edit-rights"
                @click="edit(g)"
              >
                {{ t('mcp.editRights') }}
              </button>
              <button
                type="button"
                class="btn btn-sm btn-outline-danger"
                :aria-label="t('mcp.revokeAria', { client: g.client_name, user: g.username })"
                @click="revoke(g)"
              >
                {{ t('mcp.revoke') }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </template>
    <GrantRightsDialog
      :opened="editing"
      @close="editing = null"
      @saved="saved"
      @gone="gone"
    />
  </div>
</template>

<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPlugConnected } from '@tabler/icons-vue'
import CopyButton from '../../../components/CopyButton.vue'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { formatRelativeTime } from '../../../composables/useDateFormatter'
import { can } from '../../../shared/auth'
import type { OAuthGrant } from '../../../types/generated'
import { MCP_DOC_URL } from '../../../utils/docLinks'
import { readScopes, writeScopes } from '../lib/scopes'
import { useMCPAccess } from '../lib/useMCPAccess'
import { useScopeText } from '../lib/useScopeText'
import GrantRightsDialog from './GrantRightsDialog.vue'

const SOON_MS = 30 * 24 * 3600 * 1000

const props = defineProps<{
  /** Only the accesses given by the signed-in account. */
  own?: boolean
}>()

const uid = useId()
const { t, locale } = useI18n()
const { access, grants, loading, loadError, message, revoke, editing, edit, saved, gone } = useMCPAccess(() => props.own)

const day = (iso: string): string => new Date(iso).toLocaleDateString(locale.value, { dateStyle: 'long' })
const scope = useScopeText()
const rights = (scopes: string[]): string => scopes.map(scope.name).join(', ')
const endsSoon = (g: OAuthGrant): boolean => new Date(g.expires_at).getTime() - Date.now() < SOON_MS
</script>

<style scoped>
.connector-url {
  max-width: 36rem;
}
</style>
