<template>
  <div class="card mb-4">
    <div class="card-header d-flex flex-wrap align-items-center gap-2">
      <div class="me-auto">
        <h3 class="card-title mb-0">
          Nginx Proxy Manager
        </h3>
      </div>
      <button
        v-if="authIsAdmin && !showForm"
        type="button"
        class="btn btn-sm btn-primary flex-shrink-0"
        @click="openAddForm"
      >
        <IconPlus
          :size="16"
          class="icon me-1"
        />
        {{ t('settings.addConnection') }}
      </button>
    </div>

    <!-- Add / Edit form -->
    <div
      v-if="showForm && authIsAdmin"
      ref="formEl"
      class="card-body border-bottom"
    >
      <div class="row g-3">
        <div class="col-md-6">
          <label
            :for="`${uid}-1`"
            class="form-label"
          >{{ t('settings.name') }} *</label>
          <input
            :id="`${uid}-1`"
            v-model="form.name"
            type="text"
            class="form-control"
            placeholder="Mon NPM"
          >
        </div>
        <div class="col-md-6">
          <label
            :for="`${uid}-2`"
            class="form-label"
          >{{ t('settings.apiUrl') }} *</label>
          <input
            :id="`${uid}-2`"
            v-model="form.api_url"
            type="text"
            class="form-control"
            placeholder="http://192.168.1.10:81"
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
            inputmode="url"
          >
        </div>
        <div class="col-md-6">
          <label
            :for="`${uid}-3`"
            class="form-label"
          >{{ t('settings.identityEmail') }} *</label>
          <input
            :id="`${uid}-3`"
            v-model="form.identity"
            type="text"
            class="form-control"
            placeholder="admin@example.com"
            autocomplete="username"
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
          >
        </div>
        <div class="col-md-6">
          <label
            :for="`${uid}-4`"
            class="form-label"
          >{{ t('settings.password') }} {{ editingId ? t('settings.unchangedIfEmpty') : '*' }}</label>
          <input
            :id="`${uid}-4`"
            v-model="form.secret"
            type="password"
            class="form-control"
            autocomplete="new-password"
          >
        </div>
        <div class="col-md-4">
          <label
            :for="`${uid}-5`"
            class="form-label"
          >{{ t('settings.pollInterval') }}</label>
          <input
            :id="`${uid}-5`"
            v-model.number="form.poll_interval_sec"
            type="number"
            class="form-control"
            min="60"
          >
        </div>
        <div class="col-md-4 d-flex align-items-end">
          <label class="form-check form-switch mb-0">
            <input
              v-model="form.enabled"
              class="form-check-input"
              type="checkbox"
            >
            <span class="form-check-label">{{ t('settings.enabled') }}</span>
          </label>
        </div>
      </div>
      <div class="mt-3 d-flex align-items-center gap-2">
        <button
          type="button"
          class="btn btn-primary"
          :disabled="saving"
          @click="save"
        >
          {{ saving ? t('common.saving') : (editingId ? t('settings.update') : t('settings.create')) }}
        </button>
        <button
          type="button"
          class="btn"
          @click="cancelForm"
        >
          {{ t('settings.cancel') }}
        </button>
        <button
          type="button"
          class="btn ms-2"
          :disabled="testing"
          @click="testForm"
        >
          {{ testing ? t('settings.testingShort') : t('settings.testConnection') }}
        </button>
        <span
          v-if="formMsg"
          :class="['ms-auto small', formOk ? 'text-success' : 'text-danger']"
        >{{ formMsg }}</span>
      </div>
    </div>

    <!-- Connections list -->
    <LoadingSkeleton
      v-if="loading && !connections.length"
      variant="list"
    />
    <EmptyState
      v-else-if="!connections.length"
      :icon="IconPlugConnected"
      :title="t('settings.noNpmConnections')"
    />
    <div
      v-else
      class="list-group list-group-flush"
    >
      <div
        v-for="conn in connections"
        :key="conn.id"
        class="list-group-item d-flex flex-wrap align-items-center gap-2"
        data-test="connection"
      >
        <div class="me-auto text-break">
          <div>
            <span class="fw-medium me-2">{{ conn.name }}</span>
            <span
              class="badge"
              :class="connectionStatus(conn).class"
            >{{ connectionStatus(conn).text }}</span>
          </div>
          <div class="text-secondary small">
            <span class="font-monospace">{{ conn.api_url }}</span>
            · {{ conn.identity }}
            · {{ t('settings.proxyHostCount', { n: conn.proxy_host_count }, conn.proxy_host_count ?? 0) }}
          </div>
          <div
            v-if="conn.last_success_at"
            class="text-secondary small"
          >
            {{ t('settings.lastContactAt', { when: formatDateTime(conn.last_success_at) }) }}
          </div>
          <div
            v-if="conn.enabled && conn.last_error"
            class="text-danger small"
          >
            {{ conn.last_error }}
          </div>
        </div>
        <div
          v-if="authIsAdmin"
          class="d-flex gap-2 gap-md-0"
        >
          <button
            type="button"
            class="btn btn-icon btn-sm btn-ghost-secondary"
            :title="t('settings.edit')"
            :aria-label="t('settings.edit')"
            @click="openEditForm(conn)"
          >
            <IconPencil :size="16" />
          </button>
          <button
            type="button"
            class="btn btn-icon btn-sm px-2 px-md-0 btn-ghost-secondary"
            :title="t('settings.refreshNowTooltip')"
            :aria-label="t('settings.refreshNowTooltip')"
            @click="refreshNow(conn)"
          >
            <IconRefresh :size="16" />
            <span class="d-md-none ms-1">{{ t('settings.pollShort') }}</span>
          </button>
          <button
            type="button"
            class="btn btn-icon btn-sm btn-ghost-danger ms-auto ms-md-0"
            :title="t('settings.delete')"
            :aria-label="t('settings.delete')"
            @click="remove(conn)"
          >
            <IconTrash :size="16" />
          </button>
        </div>
      </div>
    </div>

    <div
      v-if="listMsg"
      class="card-footer"
    >
      <span :class="['small', listOk ? 'text-success' : 'text-danger']">{{ listMsg }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPencil, IconPlugConnected, IconPlus, IconRefresh, IconTrash } from '@tabler/icons-vue'
import { npmApi } from '../../api/npm'
import type { NPMConnection } from '../../types/npm'
import { getApiErrorMessage } from '../../api/client'
import { useConnectionCrud } from '../../composables/useConnectionCrud'
import { revealOnOpen } from '../../composables/useReveal'
import EmptyState from '../EmptyState.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import { connectionStatus } from '../../utils/connectionStatus'
import { formatDateTime } from '../../utils/formatters'

const uid = useId()

const { t } = useI18n()

withDefaults(defineProps<{
  authIsAdmin?: boolean
}>(), {
  authIsAdmin: false,
})

interface NPMForm {
  name: string
  api_url: string
  identity: string
  secret: string
  enabled: boolean
  poll_interval_sec: number
}

const {
  items: connections, loading, showForm, editingId, form, saving, formMsg, formOk, listMsg, listOk,
  openAddForm, openEditForm, cancelForm, save, remove, runListAction,
} = useConnectionCrud<NPMConnection, NPMForm>({
  list: async () => (await npmApi.listConnections()).data.connections ?? [],
  create: (f) => npmApi.createConnection(f),
  update: (id, f) => npmApi.updateConnection(id, f),
  remove: (id) => npmApi.deleteConnection(id),
  emptyForm: () => ({ name: '', api_url: '', identity: '', secret: '', enabled: true, poll_interval_sec: 3600 }),
  toForm: (conn) => ({
    name: conn.name,
    api_url: conn.api_url,
    identity: conn.identity,
    secret: '',
    enabled: conn.enabled ?? true,
    poll_interval_sec: conn.poll_interval_sec ?? 3600,
  }),
  validate: (f, editing) => {
    if (!f.name || !f.api_url || !f.identity) return t('settings.nameUrlIdentityRequired')
    if (!editing && !f.secret) return t('settings.passwordRequiredOnCreate')
    return ''
  },
  keys: {
    created: 'settings.connectionCreated',
    updated: 'settings.connectionUpdated',
    deleted: 'settings.connectionDeleted',
    deleteTitle: 'settings.deleteNpmConnectionTitle',
    deleteMessage: 'settings.deleteNpmConnectionMsg',
  },
})

const formEl = ref<HTMLElement | null>(null)
revealOnOpen(() => showForm.value && (editingId.value ?? 'new'), () => formEl.value)

const testing = ref(false)

async function testForm(): Promise<void> {
  if (!form.value.api_url || !form.value.identity || !form.value.secret) {
    formMsg.value = t('settings.fillUrlIdentityPasswordToTest')
    formOk.value = false
    return
  }
  testing.value = true
  formMsg.value = ''
  try {
    const res = await npmApi.testConnection({
      api_url: form.value.api_url,
      identity: form.value.identity,
      secret: form.value.secret,
    })
    formOk.value = !!res.data.success
    formMsg.value = res.data.success ? t('settings.connectionSuccessful') : (res.data.error || t('settings.connectionFailed'))
  } catch (e: unknown) {
    formMsg.value = getApiErrorMessage(e, t('settings.networkError'))
    formOk.value = false
  } finally {
    testing.value = false
  }
}

function refreshNow(conn: NPMConnection): Promise<void> {
  return runListAction(() => npmApi.refreshNow(conn.id), t('settings.refreshTriggeredFor', { name: conn.name }))
}
</script>
