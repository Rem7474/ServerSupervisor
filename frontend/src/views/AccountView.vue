<template>
  <div>
    <!-- Forced password change banner -->
    <div
      v-if="auth.mustChangePassword"
      class="alert alert-warning alert-dismissible mb-4"
      role="alert"
    >
      <div class="d-flex align-items-center">
        <IconAlertTriangle
          :size="24"
          class="icon alert-icon me-2"
        />
        <strong>{{ t('account.passwordChangeRequiredTitle') }}</strong>&nbsp;{{ t('account.passwordChangeRequiredMessage') }}
      </div>
    </div>

    <div class="page-header mb-4">
      <div class="row align-items-center">
        <div class="col-auto">
          <div class="page-pretitle">
            <router-link
              to="/"
              class="text-decoration-none"
            >
              {{ t('account.dashboardBreadcrumb') }}
            </router-link>
            <span class="text-muted mx-1">/</span>
            <span>{{ t('common.myAccount') }}</span>
          </div>
          <h1 class="page-title">
            {{ t('common.myAccount') }}
          </h1>
          <div class="text-secondary">
            {{ t('account.manageAccountSubtitle') }}
          </div>
        </div>
      </div>
    </div>

    <!-- Tabs nav -->
    <EntityTabShell
      :model-value="activeTab"
      :tabs="accountTabs"
      nav-margin-class="mb-4"
      @update:model-value="onAccountTabChange"
    >
      <!-- ── Onglet Profil ── -->
      <template #profile>
        <div class="row row-cards">
          <!-- Profile info card -->
          <div class="col-12 col-lg-4">
            <div class="card">
              <div class="card-body text-center py-4">
                <div class="avatar avatar-xl rounded-circle bg-azure-lt mx-auto mb-3">
                  {{ auth.username?.slice(0, 2).toUpperCase() }}
                </div>
                <div class="h3 mb-1">
                  {{ profile?.username || auth.username }}
                </div>
                <div class="mb-3">
                  <span
                    class="badge"
                    :class="roleBadgeClass"
                  >{{ roleLabel }}</span>
                </div>
                <div
                  v-if="profile?.created_at"
                  class="text-secondary small"
                >
                  {{ t('account.memberSinceLabel', { date: formatDate(profile.created_at) }) }}
                </div>
              </div>
              <div class="card-footer text-center py-3">
                <div class="row g-3">
                  <div class="col-6 border-end">
                    <div class="text-secondary small">
                      {{ t('account.mfaLabel') }}
                    </div>
                    <div
                      class="fw-bold"
                      :class="profile?.mfa_enabled ? 'text-success' : 'text-secondary'"
                    >
                      {{ profile?.mfa_enabled ? t('account.enabledWord') : t('account.disabledWord') }}
                    </div>
                  </div>
                  <div class="col-6">
                    <div class="text-secondary small">
                      {{ t('common.status') }}
                    </div>
                    <div class="fw-bold text-success">
                      {{ t('account.activeWord') }}
                    </div>
                  </div>
                </div>
              </div>
            </div>

            <!-- MFA card -->
            <div class="card mt-4">
              <div class="card-header">
                <h3 class="card-title">
                  <IconLock
                    :size="24"
                    class="icon me-2"
                  />
                  {{ t('account.twoFactorAuthTitle') }}
                </h3>
              </div>
              <div class="card-body">
                <div class="d-flex align-items-center justify-content-between mb-3">
                  <div>
                    <div class="fw-bold">
                      TOTP (Authenticator)
                    </div>
                    <div class="text-secondary small">
                      Google Authenticator, Authy, etc.
                    </div>
                  </div>
                  <span
                    class="badge"
                    :class="profile?.mfa_enabled ? 'bg-success-lt text-success' : 'bg-warning-lt text-warning'"
                  >
                    {{ profile?.mfa_enabled ? t('account.activeWord') : t('account.inactiveWord') }}
                  </span>
                </div>
                <button
                  type="button"
                  class="btn w-100"
                  @click="activeTab = 'logins'"
                >
                  {{ t('account.manageMfaButton') }}
                </button>
              </div>
            </div>
          </div>

          <!-- Change password -->
          <div class="col-12 col-lg-8">
            <div class="card">
              <div class="card-header">
                <h3 class="card-title">
                  <IconKey
                    :size="24"
                    class="icon me-2"
                  />
                  {{ t('account.changePasswordTitle') }}
                </h3>
              </div>
              <div class="card-body">
                <form @submit.prevent="submitChangePassword">
                  <div class="mb-3">
                    <label
                      :for="`${uid}-1`"
                      class="form-label required"
                    >{{ t('account.currentPasswordLabel') }}</label>
                    <input
                      :id="`${uid}-1`"
                      v-model="pwForm.current"
                      type="password"
                      class="form-control"
                      :class="{ 'is-invalid': pwErrors.current }"
                      required
                    >
                    <div
                      v-if="pwErrors.current"
                      class="invalid-feedback"
                    >
                      {{ pwErrors.current }}
                    </div>
                  </div>
                  <div class="mb-3">
                    <label
                      :for="`${uid}-2`"
                      class="form-label required"
                    >{{ t('account.newPasswordLabel') }}</label>
                    <input
                      :id="`${uid}-2`"
                      v-model="pwForm.next"
                      type="password"
                      class="form-control"
                      :class="{ 'is-invalid': pwErrors.next }"
                      required
                    >
                    <div
                      v-if="pwErrors.next"
                      class="invalid-feedback"
                    >
                      {{ pwErrors.next }}
                    </div>
                    <div
                      v-if="pwStrengthMeta"
                      class="mt-2"
                    >
                      <div class="progress progress-sm">
                        <div
                          class="progress-bar"
                          :class="pwStrengthMeta.cls"
                          :style="{ width: pwStrengthMeta.width }"
                        />
                      </div>
                      <div class="form-hint mt-1">
                        {{ t('account.passwordStrengthPrefix') }} <span :class="{ 'text-danger': pwStrength <= 1, 'text-warning': pwStrength === 2, 'text-success': pwStrength >= 4 }">{{ pwStrengthMeta.label }}</span>
                      </div>
                    </div>
                    <div
                      v-else
                      class="form-hint"
                    >
                      {{ t('account.atLeast8CharsHint') }}
                    </div>
                  </div>
                  <div class="mb-4">
                    <label
                      :for="`${uid}-3`"
                      class="form-label required"
                    >{{ t('account.confirmNewPasswordLabel') }}</label>
                    <input
                      :id="`${uid}-3`"
                      v-model="pwForm.confirm"
                      type="password"
                      class="form-control"
                      :class="{ 'is-invalid': pwErrors.confirm }"
                      required
                    >
                    <div
                      v-if="pwErrors.confirm"
                      class="invalid-feedback"
                    >
                      {{ pwErrors.confirm }}
                    </div>
                  </div>

                  <p class="form-hint mb-3">
                    {{ t('account.passwordChangeRevokesApiKeysHint') }}
                  </p>

                  <div
                    v-if="pwError"
                    class="alert alert-danger mb-3"
                    role="alert"
                  >
                    {{ pwError }}
                  </div>
                  <div
                    v-if="pwSuccess"
                    class="alert alert-success mb-3"
                    role="alert"
                  >
                    {{ pwSuccess }}
                  </div>

                  <div class="d-flex gap-2">
                    <button
                      type="submit"
                      class="btn btn-primary"
                      :disabled="pwLoading"
                    >
                      <span
                        v-if="pwLoading"
                        class="spinner-border spinner-border-sm me-2"
                      />
                      {{ pwLoading ? t('common.saving') : t('account.updatePasswordButton') }}
                    </button>
                    <button
                      v-if="!auth.mustChangePassword"
                      type="button"
                      class="btn"
                      @click="resetPwForm"
                    >
                      {{ t('common.cancel') }}
                    </button>
                  </div>
                </form>
              </div>
            </div>
          </div>
        </div>
      </template>

      <!-- ── Onglet Historique ── -->
      <template #history>
        <div class="d-flex flex-column flex-lg-row align-items-lg-start gap-3">
          <!-- Table principale -->
          <div class="flex-lg-fill min-w-0">
            <div class="card">
              <div class="card-header d-flex align-items-center justify-content-between">
                <h3 class="card-title mb-0">
                  <IconClock
                    :size="24"
                    class="icon me-2"
                  />
                  {{ t('account.recentActivityTitle') }}
                </h3>
                <span
                  v-if="myCommands.length"
                  class="badge bg-azure-lt text-azure"
                >{{ myCommands.length }}</span>
              </div>
              <div class="table-responsive">
                <table
                  class="table table-vcenter card-table table-mobile-md"
                  role="table"
                >
                  <thead>
                    <tr>
                      <th>{{ t('account.dateColumn') }}</th>
                      <th>{{ t('account.hostColumnLabel') }}</th>
                      <th>{{ t('account.typeColumn') }}</th>
                      <th>{{ t('account.commandColumn') }}</th>
                      <th>{{ t('common.status') }}</th>
                      <th>{{ t('account.durationColumn') }}</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody role="rowgroup">
                    <tr v-if="cmdsLoading && !myCommands.length">
                      <td
                        colspan="7"
                        class="py-2"
                      >
                        <LoadingSkeleton
                          variant="table"
                          :lines="4"
                        />
                      </td>
                    </tr>
                    <tr v-else-if="!myCommands.length">
                      <td colspan="7">
                        <EmptyState :title="t('account.noRecentActivityTitle')" />
                      </td>
                    </tr>
                    <tr
                      v-for="cmd in myCommands"
                      :key="cmd.id"
                      class="flex-row"
                      :class="{ 'table-active': selectedCmd?.id === cmd.id }"
                      role="row"
                    >
                      <td
                        class="text-secondary small d-none d-md-table-cell"
                        role="cell"
                      >
                        {{ formatDateTime(cmd.created_at) }}
                      </td>
                      <td
                        class="flex-fill overflow-hidden"
                        role="cell"
                      >
                        <div class="d-flex align-items-start gap-2">
                          <router-link
                            :to="`/hosts/${cmd.host_id}`"
                            class="text-decoration-none fw-semibold me-auto"
                            :class="{ 'text-break': isPhone }"
                          >
                            {{ cmd.host_name || cmd.host_id }}
                          </router-link>
                          <span
                            v-if="isPhone"
                            class="flex-shrink-0"
                            :class="statusClass(cmd.status)"
                          >{{ commandStatusLabel(cmd.status) }}</span>
                        </div>
                        <template v-if="isPhone">
                          <div class="small text-secondary text-truncate">
                            {{ formatDateTime(cmd.created_at) }} · {{ moduleLabel(cmd.module) }}
                          </div>
                          <div class="text-break mt-1">
                            <code class="small">{{ cmdLabel(cmd) }}</code>
                          </div>
                        </template>
                      </td>
                      <td
                        class="d-none d-md-table-cell"
                        role="cell"
                      >
                        <span :class="moduleClass(cmd.module)">{{ moduleLabel(cmd.module) }}</span>
                      </td>
                      <td
                        class="text-break d-none d-md-table-cell"
                        role="cell"
                      >
                        <code class="small">{{ cmdLabel(cmd) }}</code>
                      </td>
                      <td
                        class="d-none d-md-table-cell"
                        role="cell"
                      >
                        <span :class="statusClass(cmd.status)">{{ commandStatusLabel(cmd.status) }}</span>
                      </td>
                      <td
                        class="text-secondary small d-none d-md-table-cell"
                        role="cell"
                      >
                        {{ formatDuration(cmd.started_at, cmd.ended_at) }}
                      </td>
                      <td
                        class="text-md-end"
                        role="cell"
                      >
                        <RowActions
                          :actions="rowActions(cmd)"
                          :name="cmd.host_name || cmd.host_id"
                        />
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>

          <CommandLogPanel
            :command="selectedCmd"
            :show="showConsole"
            wrapper-class="col-12 col-lg-6 col-xl-5 sticky-lg-top vh-100"
            :title="t('account.consoleTitle')"
            :empty-text="t('account.noActiveConsoleText')"
            @close="closeLogViewer"
            @open="showConsole = true"
          />
        </div>
      </template>

      <!-- ── Onglet Connexions ── -->
      <template #logins>
        <AccountSecurityPanel />
      </template>

      <!-- ── Onglet Clés API ── -->
      <template #apiKeys>
        <component
          :is="card.component"
          v-for="card in apiKeysCards"
          :key="card.key"
        />
      </template>
    </EntityTabShell>
  </div>
</template>

<script setup lang="ts">
import { computed, useId, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconAlertTriangle, IconClock, IconFileText, IconKey, IconLock } from '@tabler/icons-vue'
import AccountApiKeysPanel from '../components/account/AccountApiKeysPanel.vue'
import AccountSecurityPanel from '../components/account/AccountSecurityPanel.vue'
import CommandLogPanel from '../components/host/CommandLogPanel.vue'
import EmptyState from '../components/EmptyState.vue'
import EntityTabShell, { type EntityTab } from '../components/EntityTabShell.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import RowActions, { type RowAction } from '../shared/ui/RowActions.vue'
import { useMediaQuery } from '../composables/useMediaQuery'
import { rowIcon } from '../utils/rowIcon'
import { commandStatusLabel } from '../utils/commandStatus'
import { useAccount } from '../composables/useAccount'
import { can } from '../shared/auth'
import { moduleAccountSections, placed } from '../app/registry'

const uid = useId()
const isPhone = useMediaQuery('(max-width: 767.98px)')
const logsIcon = rowIcon(IconFileText, { size: 14 })

const { t } = useI18n()

const {
  auth,
  activeTab,
  showConsole,
  profile,
  pwForm,
  pwErrors,
  pwError,
  pwSuccess,
  pwLoading,
  pwStrength,
  pwStrengthMeta,
  cmdsLoading,
  myCommands,
  selectedCmd,
  roleBadgeClass,
  roleLabel,
  formatDate,
  formatDateTime,
  formatDuration,
  cmdLabel,
  statusClass,
  moduleLabel,
  moduleClass,
  openLogViewer,
  closeLogViewer,
  resetPwForm,
  submitChangePassword,
  switchToHistorique,
} = useAccount()

function rowActions(cmd: (typeof myCommands.value)[number]): RowAction[] {
  return [{
    key: 'logs',
    label: t('account.viewLogsTooltip'),
    icon: logsIcon,
    disabled: !cmd.output && cmd.status === 'pending',
    run: () => openLogViewer(cmd),
  }]
}

const accountTabs = computed<EntityTab[]>(() => [
  { key: 'profile', label: t('account.profileTab') },
  ...(can('commands.read') ? [{
    key: 'history',
    label: t('account.historyTab'),
    badges: myCommands.value.length
      ? [{ value: myCommands.value.length, badgeClass: 'badge bg-azure-lt text-azure ms-1' }]
      : [],
  }] : []),
  { key: 'logins', label: t('account.connectionsTab'), lazy: true },
  { key: 'apiKeys', label: t('account.apiKeysTab'), lazy: true },
])

const apiKeysCards = placed<{ key: string; component: Component }>([
  { order: 10, entry: { key: 'apiKeys', component: AccountApiKeysPanel } },
  ...moduleAccountSections.map(({ order, key, component }) => ({ order, entry: { key, component } })),
])

function onAccountTabChange(key: string): void {
  if (key === 'history') switchToHistorique()
  else activeTab.value = key
}
</script>
