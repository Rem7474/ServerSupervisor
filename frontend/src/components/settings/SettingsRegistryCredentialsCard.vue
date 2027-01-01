<template>
  <div class="card mb-4">
    <div class="card-header d-flex flex-wrap flex-sm-nowrap align-items-center gap-2">
      <div class="me-auto">
        <h3 class="card-title mb-0">
          {{ t('settings.registryTitle') }}
        </h3>
        <div class="text-secondary small">
          {{ t('settings.registryDesc') }}
        </div>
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
        {{ t('settings.addCredential') }}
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
            placeholder="GHCR mon-org"
          >
        </div>
        <div class="col-md-6">
          <label
            :for="`${uid}-2`"
            class="form-label"
          >{{ t('settings.registryHostLabel') }} *</label>
          <input
            :id="`${uid}-2`"
            v-model="form.registry_host"
            type="text"
            class="form-control"
            placeholder="ghcr.io"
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
          >{{ t('common.user') }} *</label>
          <input
            :id="`${uid}-3`"
            v-model="form.username"
            type="text"
            class="form-control"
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
          >{{ t('settings.passwordToken') }} {{ editingId ? t('settings.unchangedIfEmpty') : '*' }}</label>
          <input
            :id="`${uid}-4`"
            v-model="form.password"
            type="password"
            class="form-control"
            autocomplete="new-password"
          >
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
        <span
          v-if="formMsg"
          :class="['ms-auto small', formOk ? 'text-success' : 'text-danger']"
        >{{ formMsg }}</span>
      </div>
    </div>

    <!-- List -->
    <LoadingSkeleton
      v-if="loading && !credentials.length"
      variant="list"
    />
    <EmptyState
      v-else-if="!credentials.length"
      :icon="IconPlugConnected"
      :title="t('settings.noCredentialsConfigured')"
    />
    <div
      v-else
      class="list-group list-group-flush"
    >
      <div
        v-for="cred in credentials"
        :key="cred.id"
        class="list-group-item d-flex flex-wrap align-items-center gap-2"
        data-test="connection"
      >
        <div class="me-auto text-break">
          <div>
            <span class="fw-medium me-2">{{ cred.name }}</span>
          </div>
          <div class="text-secondary small">
            <span class="font-monospace">{{ cred.registry_host }}</span>
            · {{ cred.username }}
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
            :aria-label="t('settings.editCredentialAriaLabel')"
            @click="openEditForm(cred)"
          >
            <IconPencil :size="16" />
          </button>
          <button
            type="button"
            class="btn btn-icon btn-sm btn-ghost-danger ms-auto ms-md-0"
            :title="t('settings.delete')"
            :aria-label="t('settings.deleteCredentialAriaLabel')"
            @click="remove(cred)"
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
import { useId, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPencil, IconPlugConnected, IconPlus, IconTrash } from '@tabler/icons-vue'
import api from '../../api/index'
import type { RegistryCredential } from '../../types/tracker'
import { useConnectionCrud } from '../../composables/useConnectionCrud'
import { revealOnOpen } from '../../composables/useReveal'
import EmptyState from '../EmptyState.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'

const uid = useId()

const { t } = useI18n()

interface CredentialForm {
  name: string
  registry_host: string
  username: string
  password: string
}

withDefaults(defineProps<{
  authIsAdmin?: boolean
}>(), {
  authIsAdmin: false,
})

const {
  items: credentials, loading, showForm, editingId, form, saving, formMsg, formOk, listMsg, listOk,
  openAddForm, openEditForm, cancelForm, save, remove,
} = useConnectionCrud<RegistryCredential, CredentialForm>({
  list: async () => {
    const data = (await api.getRegistryCredentials()).data
    return Array.isArray(data?.credentials) ? data.credentials : []
  },
  create: (f) => api.createRegistryCredential(f),
  update: (id, f) => api.updateRegistryCredential(id, f),
  remove: (id) => api.deleteRegistryCredential(id),
  emptyForm: () => ({ name: '', registry_host: '', username: '', password: '' }),
  toForm: (cred) => ({ name: cred.name, registry_host: cred.registry_host, username: cred.username, password: '' }),
  validate: (f, editing) => {
    if (!f.name || !f.registry_host || !f.username) return t('settings.nameHostUserRequired')
    if (!editing && !f.password) return t('settings.passwordRequiredOnCreate')
    return ''
  },
  keys: {
    created: 'settings.credentialCreated',
    updated: 'settings.credentialUpdated',
    deleted: 'settings.credentialDeleted',
    deleteTitle: 'settings.deleteCredentialTitle',
    deleteMessage: 'settings.deleteCredentialMsg',
  },
})

const formEl = ref<HTMLElement | null>(null)
revealOnOpen(() => showForm.value && (editingId.value ?? 'new'), () => formEl.value)
</script>
