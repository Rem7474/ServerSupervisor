<template>
  <div>
    <div class="card">
      <div class="card-header d-flex align-items-center justify-content-between">
        <h3 class="card-title mb-0">
          <IconKey
            :size="24"
            class="icon me-2"
          />
          {{ t('account.apiKeysTitle') }}
        </h3>
        <button
          type="button"
          class="btn btn-sm btn-primary"
          @click="openCreate"
        >
          <IconPlus
            :size="14"
            class="icon me-1"
          />
          {{ t('account.apiKeyCreateButton') }}
        </button>
      </div>
      <div class="card-body">
        <button
          type="button"
          class="btn btn-link px-0 d-md-none"
          :aria-expanded="showHelp"
          :aria-controls="`${uid}-help`"
          @click="showHelp = !showHelp"
        >
          {{ showHelp ? t('account.apiKeyHelpHide') : t('account.apiKeyHelpShow') }}
        </button>
        <div
          :id="`${uid}-help`"
          :class="{ 'd-none d-md-block': !showHelp }"
        >
          <p class="text-secondary mb-2">
            {{ t('account.apiKeysExplanation') }}
          </p>
          <p class="text-secondary small mb-2">
            {{ t('account.apiKeysRevocationHint') }}
          </p>
          <p class="text-secondary small mb-3">
            {{ t('account.apiKeysUsageHint') }}
            <code>Authorization: Bearer ssk_…</code>
            ·
            <a
              href="/api/v1/openapi.json"
              target="_blank"
              rel="noopener"
              class="text-decoration-none"
            >{{ t('account.apiKeysSpecLink') }}</a>
          </p>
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
          v-if="loading && !keys.length"
          variant="list"
        />
        <EmptyState
          v-else-if="!keys.length"
          :title="t('account.apiKeysEmptyTitle')"
          :subtitle="t('account.apiKeysEmptyDescription')"
        />
        <div
          v-else
          class="table-responsive"
        >
          <SortSelect
            v-model:sort-key="sortKey"
            v-model:direction="sortDir"
            :options="sortOptions"
            class="d-md-none my-2"
          />
          <table class="table table-vcenter table-striped card-table table-mobile-md">
            <thead>
              <tr>
                <th>
                  <SortableHeader
                    :label="t('account.apiKeyColumnName')"
                    :active="sortKey === 'name'"
                    :direction="sortDir"
                    @toggle="toggleSort('name')"
                  />
                </th>
                <th>
                  <SortableHeader
                    :label="t('account.apiKeyColumnPrefix')"
                    :active="sortKey === 'prefix'"
                    :direction="sortDir"
                    @toggle="toggleSort('prefix')"
                  />
                </th>
                <th>
                  <SortableHeader
                    :label="t('account.apiKeyColumnScope')"
                    :active="sortKey === 'scope'"
                    :direction="sortDir"
                    @toggle="toggleSort('scope')"
                  />
                </th>
                <th>
                  <SortableHeader
                    :label="t('account.apiKeyColumnLastUsed')"
                    :active="sortKey === 'last_used_at'"
                    :direction="sortDir"
                    @toggle="toggleSort('last_used_at')"
                  />
                </th>
                <th>
                  <SortableHeader
                    :label="t('account.apiKeyColumnExpires')"
                    :active="sortKey === 'expires_at'"
                    :direction="sortDir"
                    @toggle="toggleSort('expires_at')"
                  />
                </th>
                <th>
                  <SortableHeader
                    :label="t('account.apiKeyColumnStatus')"
                    :active="sortKey === 'status'"
                    :direction="sortDir"
                    @toggle="toggleSort('status')"
                  />
                </th>
                <th class="text-end">
                  <span class="visually-hidden">{{ t('account.apiKeyColumnActions') }}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="key in sortedKeys"
                :key="key.id"
                class="flex-row flex-wrap"
                :class="{ 'text-secondary': apiKeyStatus(key) !== 'active' }"
              >
                <td class="text-break flex-fill order-first">
                  <div class="fw-medium">
                    {{ key.name }}
                  </div>
                  <div class="small text-secondary text-nowrap">
                    {{ t('account.addedOnLabel', { date: formatExactDate(key.created_at) }) }}
                  </div>
                </td>
                <td class="d-none d-md-table-cell">
                  <code>{{ key.prefix }}</code>
                </td>
                <td class="flex-fill">
                  <span
                    class="badge"
                    :class="key.scope === 'write' ? 'bg-warning-lt text-warning' : 'bg-secondary-lt text-secondary'"
                  >{{ key.scope === 'write' ? t('account.apiKeyScopeWrite') : t('account.apiKeyScopeRead') }}</span>
                </td>
                <td class="small d-none d-md-table-cell">
                  {{ key.last_used_at ? formatRelativeTime(key.last_used_at) : t('account.apiKeyNeverUsed') }}
                </td>
                <td
                  class="small flex-fill"
                  :data-label="t('account.apiKeyColumnExpires')"
                >
                  {{ key.expires_at ? formatExactDate(key.expires_at) : t('account.apiKeyNoExpiry') }}
                </td>
                <td class="flex-fill order-first text-end text-md-start">
                  <span
                    class="badge"
                    :class="statusClass[apiKeyStatus(key)]"
                  >{{ t(statusLabel[apiKeyStatus(key)]) }}</span>
                </td>
                <td
                  class="text-md-end flex-fill"
                  :class="key.revoked_at ? 'd-none d-md-table-cell' : ''"
                >
                  <div class="btn-list justify-content-md-end flex-wrap flex-md-nowrap">
                    <button
                      v-if="!key.revoked_at"
                      type="button"
                      class="btn btn-sm btn-ghost-danger"
                      :title="t('account.apiKeyRevokeButton')"
                      :aria-label="t('account.apiKeyRevokeAriaLabel', { name: key.name })"
                      @click="revoke(key)"
                    >
                      <IconTrash :size="16" />
                      <span class="d-md-none ms-1">{{ t('account.apiKeyRevokeButton') }}</span>
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- Creation dialog: form, then the one-time secret -->
    <div
      v-if="showCreate"
      ref="modalRef"
      class="modal modal-blur fade show d-block"
      tabindex="-1"
      role="dialog"
      aria-modal="true"
      :aria-labelledby="`${uid}-title`"
      @click.self="!secret && closeCreate()"
    >
      <div class="modal-dialog modal-dialog-centered modal-dialog-scrollable modal-fullscreen-sm-down">
        <form
          class="modal-content"
          @submit.prevent="create"
        >
          <div class="modal-header">
            <h5
              :id="`${uid}-title`"
              class="modal-title"
            >
              {{ secret ? t('account.apiKeyCreatedTitle') : t('account.apiKeyCreateTitle') }}
            </h5>
            <button
              v-if="!secret"
              type="button"
              class="btn-close"
              :aria-label="t('common.close')"
              @click="closeCreate"
            />
          </div>

          <div
            v-if="!secret"
            class="modal-body"
          >
            <div class="mb-3">
              <label
                :for="`${uid}-name`"
                class="form-label required"
              >{{ t('account.apiKeyNameLabel') }}</label>
              <input
                :id="`${uid}-name`"
                v-model="name"
                type="text"
                class="form-control"
                maxlength="100"
                required
                :placeholder="t('account.apiKeyNamePlaceholder')"
              >
            </div>
            <div class="mb-3">
              <label
                :for="`${uid}-scope`"
                class="form-label"
              >{{ t('account.apiKeyScopeLabel') }}</label>
              <select
                :id="`${uid}-scope`"
                v-model="scope"
                class="form-select"
              >
                <option value="read">
                  {{ t('account.apiKeyScopeRead') }}
                </option>
                <option value="write">
                  {{ t('account.apiKeyScopeWrite') }}
                </option>
              </select>
              <div class="form-hint">
                {{ scope === 'write' ? t('account.apiKeyScopeWriteHint') : t('account.apiKeyScopeReadHint') }}
              </div>
              <div
                v-if="adminWrite"
                class="alert alert-warning mt-2 mb-0"
                role="alert"
              >
                {{ t('account.apiKeyAdminWriteWarning') }}
              </div>
            </div>
            <div class="mb-1">
              <label
                :for="`${uid}-expiry`"
                class="form-label"
              >{{ t('account.apiKeyExpiryLabel') }}</label>
              <select
                :id="`${uid}-expiry`"
                v-model.number="expiresInDays"
                class="form-select"
              >
                <option
                  v-for="days in API_KEY_EXPIRY_OPTIONS"
                  :key="days"
                  :value="days"
                >
                  {{ days === 0 ? t('account.apiKeyExpiryNever') : t('account.apiKeyExpiryDays', { count: days }, days) }}
                </option>
              </select>
            </div>
            <div
              v-if="createError"
              class="alert alert-danger mt-3 mb-0"
              role="alert"
            >
              {{ createError }}
            </div>
          </div>

          <div
            v-else
            class="modal-body"
          >
            <div
              class="alert alert-warning"
              role="alert"
            >
              {{ t('account.apiKeySecretWarning') }}
            </div>
            <label
              :for="`${uid}-secret`"
              class="form-label"
            >{{ t('account.apiKeySecretLabel') }}</label>
            <!-- Shown once: the whole key must be readable, so that it can be copied by hand. -->
            <div class="d-flex align-items-start gap-2">
              <textarea
                :id="`${uid}-secret`"
                :value="secret"
                rows="4"
                class="form-control font-monospace text-break"
                autocomplete="off"
                spellcheck="false"
                readonly
                @focus="($event.target as HTMLTextAreaElement).select()"
              />
              <button
                type="button"
                class="btn btn-icon api-key-copy"
                :title="copied ? t('account.apiKeyCopiedLabel') : t('account.apiKeyCopyButton')"
                :aria-label="copied ? t('account.apiKeyCopiedLabel') : t('account.apiKeyCopyButton')"
                @click="copySecret"
              >
                <IconCheck
                  v-if="copied"
                  :size="16"
                  class="icon"
                />
                <IconCopy
                  v-else
                  :size="16"
                  class="icon"
                />
              </button>
            </div>
            <div
              class="visually-hidden"
              aria-live="polite"
            >
              {{ copied ? t('account.apiKeyCopiedLabel') : '' }}
            </div>
          </div>

          <div class="modal-footer">
            <template v-if="!secret">
              <button
                type="button"
                class="btn"
                @click="closeCreate"
              >
                {{ t('common.cancel') }}
              </button>
              <button
                type="submit"
                class="btn btn-primary"
                :disabled="!name.trim() || creating"
              >
                <span
                  v-if="creating"
                  class="spinner-border spinner-border-sm me-1"
                />
                {{ t('account.apiKeyCreateSubmit') }}
              </button>
            </template>
            <button
              v-else
              type="button"
              class="btn btn-primary"
              @click="closeCreate"
            >
              {{ t('account.apiKeySecretDone') }}
            </button>
          </div>
        </form>
      </div>
    </div>
    <div
      v-if="showCreate"
      class="modal-backdrop fade show"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconCheck, IconCopy, IconKey, IconPlus, IconTrash } from '@tabler/icons-vue'
import EmptyState from '../EmptyState.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import SortableHeader from '../common/SortableHeader.vue'
import { useTableSort } from '../../composables/useTableSort'
import { API_KEY_EXPIRY_OPTIONS, apiKeyStatus, useApiKeys } from '../../composables/useApiKeys'
import type { ApiKeyStatus } from '../../composables/useApiKeys'
import { useDateFormatter } from '../../composables/useDateFormatter'
import { useModalChrome } from '../../composables/useModalChrome'
import { can } from '../../shared/auth'

const { t } = useI18n()
const uid = useId()
const { formatExactDate, formatRelativeTime } = useDateFormatter()

const {
  keys,
  loading,
  error,
  success,
  showCreate,
  name,
  scope,
  expiresInDays,
  creating,
  createError,
  secret,
  copied,
  load,
  openCreate,
  closeCreate,
  create,
  copySecret,
  revoke,
} = useApiKeys()

const { sortKey, sortDir, toggleSort, sortedItems: sortedKeys } = useTableSort(
  () => keys.value,
  null,
  {
    name: (k) => k.name,
    prefix: (k) => k.prefix,
    scope: (k) => k.scope,
    last_used_at: (k) => k.last_used_at ?? null,
    expires_at: (k) => k.expires_at ?? null,
    status: (k) => apiKeyStatus(k),
  },
)

const showHelp = ref(false)

const sortOptions = computed(() => [
  { key: 'name' as const, label: t('account.apiKeyColumnName') },
  { key: 'prefix' as const, label: t('account.apiKeyColumnPrefix') },
  { key: 'scope' as const, label: t('account.apiKeyColumnScope') },
  { key: 'last_used_at' as const, label: t('account.apiKeyColumnLastUsed') },
  { key: 'expires_at' as const, label: t('account.apiKeyColumnExpires') },
  { key: 'status' as const, label: t('account.apiKeyColumnStatus') },
])

// A write key inherits every action the owner's role allows: for an admin
// that is the whole fleet, hence the explicit warning.
const adminWrite = computed(() => can('users.manage') && scope.value === 'write')

const statusClass: Record<ApiKeyStatus, string> = {
  active: 'bg-success-lt text-success',
  expired: 'bg-warning-lt text-warning',
  revoked: 'bg-secondary-lt text-secondary',
}
const statusLabel: Record<ApiKeyStatus, string> = {
  active: 'account.apiKeyStatusActive',
  expired: 'account.apiKeyStatusExpired',
  revoked: 'account.apiKeyStatusRevoked',
}

const modalRef = ref<HTMLElement | null>(null)
const mounted = ref(false)
// The secret step is persistent: ESC must not discard a key the user has not
// copied yet; only the explicit "done" button closes it.
useModalChrome(modalRef, () => mounted.value && showCreate.value, {
  onClose: closeCreate,
  persistent: () => secret.value !== '',
  autoFocus: 'first-input',
})

onMounted(() => {
  mounted.value = true
  void load()
})
</script>
