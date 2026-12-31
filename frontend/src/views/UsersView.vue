<template>
  <div>
    <div class="page-header d-flex flex-column flex-lg-row align-items-lg-end justify-content-between gap-2 mb-4">
      <div>
        <div class="page-pretitle">
          <router-link
            to="/"
            class="text-decoration-none"
          >
            {{ t('account.dashboardBreadcrumb') }}
          </router-link>
          <span class="text-muted mx-1">/</span>
          <span>{{ t('account.usersPageLabel') }}</span>
        </div>
        <h1 class="page-title">
          {{ t('account.usersPageLabel') }}
        </h1>
        <div class="text-secondary">
          {{ t('account.rolesManagementSubtitle') }}
        </div>
        <div class="text-secondary small">
          {{ t('account.hostRightsHint') }}
          <router-link
            to="/"
            class="text-decoration-none"
          >
            {{ t('account.hostRightsLink') }}
          </router-link>
        </div>
      </div>
      <PageRefreshBar
        v-model="autoRefresh"
        :interval-sec="USERS_REFRESH_SEC"
        :last-updated-at="lastUpdatedAt"
        class="mb-0"
      />
    </div>

    <!-- Create User Form -->
    <div class="card mb-4">
      <div class="card-header">
        <h3 class="card-title">
          {{ t('account.addUserTitle') }}
        </h3>
        <button
          type="button"
          class="btn btn-primary ms-auto d-md-none users-add-toggle"
          :aria-expanded="showCreateForm"
          :aria-controls="`${uid}-create`"
          @click="showCreateForm = !showCreateForm"
        >
          {{ showCreateForm ? t('common.close') : t('account.addButtonLabel') }}
        </button>
      </div>
      <div
        :id="`${uid}-create`"
        class="card-body"
        :class="{ 'd-none d-md-block': !showCreateForm }"
      >
        <form
          autocomplete="off"
          @submit.prevent="createUser"
        >
          <div class="row g-3">
            <div class="col-md-4">
              <label
                :for="`${uid}-1`"
                class="form-label"
              >{{ t('account.usernameLabel') }}</label>
              <input
                :id="`${uid}-1`"
                v-model="newUserForm.username"
                name="username"
                type="text"
                class="form-control"
                placeholder="john_doe"
                autocomplete="username"
                autocapitalize="none"
                spellcheck="false"
                required
                :disabled="creatingUser"
                autocorrect="off"
              >
            </div>
            <div class="col-md-4">
              <label
                :for="`${uid}-2`"
                class="form-label"
              >{{ t('account.passwordLabel') }}</label>
              <input
                :id="`${uid}-2`"
                v-model="newUserForm.password"
                name="new-password"
                type="password"
                class="form-control"
                autocomplete="new-password"
                required
                :disabled="creatingUser"
              >
            </div>
            <div class="col-md-3">
              <label
                :for="`${uid}-3`"
                class="form-label"
              >{{ t('account.roleLabel') }}</label>
              <select
                :id="`${uid}-3`"
                v-model="newUserForm.role"
                class="form-select"
                :disabled="creatingUser"
                name="role"
                autocomplete="off"
              >
                <option value="viewer">
                  {{ t('account.roleViewer') }}
                </option>
                <option value="operator">
                  {{ t('account.roleOperator') }}
                </option>
                <option value="admin">
                  {{ t('account.roleAdmin') }}
                </option>
              </select>
            </div>
            <div class="col-md-1 d-flex align-items-end">
              <button
                type="submit"
                class="btn btn-primary w-100"
                :disabled="creatingUser"
              >
                {{ creatingUser ? t('account.creatingEllipsisLabel') : t('account.addButtonLabel') }}
              </button>
            </div>
          </div>
        </form>
        <div
          v-if="createMessage"
          :class="['alert mt-3 mb-0', createSuccess ? 'alert-success' : 'alert-danger']"
        >
          {{ createMessage }}
        </div>
      </div>
    </div>

    <div
      v-if="actionMessage"
      :class="['alert alert-dismissible mb-3', actionSuccess ? 'alert-success' : 'alert-danger']"
    >
      {{ actionMessage }}
      <a
        class="btn-close"
        data-bs-dismiss="alert"
        aria-label="close"
      />
    </div>

    <!-- Users List -->
    <div class="card">
      <div
        v-if="loading && !users.length"
        class="card-body"
      >
        <LoadingSkeleton
          variant="table"
          :lines="4"
        />
      </div>
      <div
        v-else
        class="table-responsive scroll-table"
      >
        <SortSelect
          v-model:sort-key="sortKey"
          v-model:direction="sortDir"
          :options="sortOptions"
          class="d-md-none m-2"
        />
        <table class="table table-vcenter table-striped card-table table-mobile-md">
          <thead class="sticky-md-top">
            <tr>
              <th>
                <SortableHeader
                  :label="t('account.userColumnLabel')"
                  :active="sortKey === 'username'"
                  :direction="sortDir"
                  @toggle="toggleSort('username')"
                />
              </th>
              <th>
                <SortableHeader
                  :label="t('account.roleLabel')"
                  :active="sortKey === 'role'"
                  :direction="sortDir"
                  @toggle="toggleSort('role')"
                />
              </th>
              <th>
                <SortableHeader
                  :label="t('account.creationColumnLabel')"
                  :active="sortKey === 'created_at'"
                  :direction="sortDir"
                  @toggle="toggleSort('created_at')"
                />
              </th>
              <th>{{ t('account.mcpColumnLabel') }}</th>
              <th class="users-actions-col" />
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="user in sortedUsers"
              :key="user.id"
              class="flex-row flex-wrap"
            >
              <td class="fw-semibold text-break col-6 col-md-auto order-first">
                <div>
                  {{ user.username }}
                  <span
                    v-if="user.username === auth.username"
                    class="badge bg-blue-lt text-blue ms-2"
                  >{{ t('account.youBadge') }}</span>
                  <span
                    v-if="user.auth_provider === 'oidc'"
                    class="badge bg-purple-lt text-purple ms-2"
                  >SSO</span>
                </div>
                <div
                  v-if="user.email"
                  class="text-secondary small font-monospace mt-1"
                >
                  {{ user.email }}
                </div>
              </td>
              <td class="col-7 col-md-auto">
                <select
                  v-model="user.role"
                  class="form-select form-select-sm"
                  :disabled="saving || user.username === auth.username"
                  :title="user.username === auth.username ? t('account.cannotEditOwnRoleTooltip') : ''"
                  @change="saveRole(user)"
                >
                  <option value="viewer">
                    {{ t('account.roleViewer') }}
                  </option>
                  <option value="operator">
                    {{ t('account.roleOperator') }}
                  </option>
                  <option value="admin">
                    {{ t('account.roleAdmin') }}
                  </option>
                </select>
              </td>
              <td class="text-secondary small d-none d-md-table-cell">
                {{ formatDate(user.created_at) }}
              </td>
              <td class="col-6 col-md-auto order-first text-end text-md-start">
                <label class="form-check form-switch mb-0">
                  <input
                    type="checkbox"
                    class="form-check-input"
                    :checked="user.can_authorize_mcp"
                    :disabled="saving"
                    :aria-label="t('account.mcpSwitchAria', { username: user.username })"
                    @click.prevent="toggleMCPAccess(user)"
                  >
                  <span class="form-check-label text-secondary small"><span class="d-md-none">{{ t('account.mcpColumnLabel') }} : </span>{{ user.can_authorize_mcp ? t('account.mcpAllowed') : t('account.mcpNotAllowed') }}</span>
                </label>
              </td>
              <td class="text-md-end col-5 col-md-auto">
                <div class="btn-list justify-content-md-end flex-wrap flex-md-nowrap">
                  <button
                    type="button"
                    class="btn btn-sm btn-ghost-danger"
                    :disabled="saving || user.username === auth.username || (isLastAdmin(user.id) && user.role === 'admin')"
                    :title="getDeleteButtonTitle(user)"
                    :aria-label="t('account.deleteUserAriaLabel')"
                    @click="deleteUser(user)"
                  >
                    <IconTrash
                      :size="14"
                      class="icon"
                    />
                    <span class="d-md-none ms-1">{{ t('common.delete') }}</span>
                  </button>
                </div>
              </td>
            </tr>
            <tr v-if="!users.length && !loading">
              <td colspan="5">
                <EmptyState :title="t('account.noUsersTitle')" />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconTrash } from '@tabler/icons-vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import PageRefreshBar from '../components/PageRefreshBar.vue'
import EmptyState from '../components/EmptyState.vue'
import SortableHeader from '../components/common/SortableHeader.vue'
import SortSelect from '../shared/ui/SortSelect.vue'
import { compareValues } from '../utils/sort'
import { useUsers } from '../composables/useUsers'

const uid = useId()

const { t } = useI18n()

const sortKey = ref<'username' | 'role' | 'created_at'>('username')
const sortDir = ref<'asc' | 'desc'>('asc')

function toggleSort(key: 'username' | 'role' | 'created_at'): void {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
  } else {
    sortKey.value = key
    sortDir.value = 'asc'
  }
}

const showCreateForm = ref(false)

const sortOptions = computed(() => [
  { key: 'username' as const, label: t('account.userColumnLabel') },
  { key: 'role' as const, label: t('account.roleLabel') },
  { key: 'created_at' as const, label: t('account.creationColumnLabel') },
])

const {
  auth,
  users,
  loading,
  saving,
  creatingUser,
  newUserForm,
  createMessage,
  createSuccess,
  actionMessage,
  actionSuccess,
  autoRefresh,
  lastUpdatedAt,
  USERS_REFRESH_SEC,
  formatDate,
  isLastAdmin,
  getDeleteButtonTitle,
  createUser,
  saveRole,
  toggleMCPAccess,
  deleteUser,
} = useUsers()

const sortedUsers = computed(() => {
  const key = sortKey.value
  const dir = sortDir.value
  return [...users.value].sort((a, b) => compareValues(a[key] ?? '', b[key] ?? '', dir))
})
</script>

<style scoped>
.users-actions-col {
  width: 200px;
}
</style>
