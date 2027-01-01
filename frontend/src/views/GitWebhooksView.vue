<template>
  <div>
    <PageHeader
      class="mb-3"
      :title="t('webhooks.pageTitle')"
      :crumbs="[{ label: t('nav.sections.control.items.dashboard'), to: '/' }, { label: t('webhooks.pageTitle').replace(' / ', ' · ') }]"
      :subtitle="t('webhooks.pageSubtitle')"
    >
      <template #actions>
        <button
          v-if="activeTab === 'trackers'"
          type="button"
          class="btn btn-outline-primary btn-sm"
          :aria-label="t('webhooks.autoUpdateButton')"
          @click="showDiscoverModal = true"
        >
          <IconSearch
            :size="14"
            class="icon me-0 me-md-1"
          />
          <span class="d-none d-md-inline">{{ t('webhooks.autoUpdateButton') }}</span>
        </button>
        <button
          type="button"
          class="btn btn-primary btn-sm"
          @click="activeTab === 'webhooks' ? openCreateWebhook() : openCreateTracker()"
        >
          <IconPlus
            :size="14"
            class="icon me-1"
          />
          {{ activeTab === 'webhooks' ? t('webhooks.newWebhookButton') : t('webhooks.newTrackerButton') }}
        </button>
      </template>
    </PageHeader>

    <div
      v-if="error"
      class="alert alert-danger mb-3"
    >
      {{ error }}
    </div>

    <EntityTabShell
      v-model="activeTab"
      :tabs="webhookTabs"
      nav-margin-class="mb-3"
    >
      <template #webhooks>
        <LoadingSkeleton
          v-if="loadingWebhooks && !webhooks.length"
          variant="card"
          :lines="3"
        />

        <div
          v-else-if="webhooks.length === 0"
          class="card"
        >
          <div class="card-body">
            <EmptyState
              :icon="IconGitBranch"
              :title="t('webhooks.noWebhookConfiguredTitle')"
              :subtitle="t('webhooks.noWebhookConfiguredSubtitle')"
              :cta-label="t('webhooks.createFirstWebhookButton')"
              @cta="openCreateWebhook"
            />
          </div>
        </div>

        <template v-else>
          <div class="row row-cards">
            <div
              v-for="webhook in pagedWebhooks"
              :key="webhook.id"
              class="col-md-6 col-xl-4"
            >
              <div
                class="card h-100"
                :class="{ 'opacity-50': !webhook.enabled }"
              >
                <div class="card-header">
                  <div class="d-flex align-items-center gap-2 flex-grow-1 min-w-0">
                    <span
                      class="badge"
                      :class="providerBadge(webhook.provider)"
                    >{{ webhook.provider }}</span>
                    <span class="fw-medium text-truncate">{{ webhook.name }}</span>
                  </div>
                  <div class="ms-auto d-flex gap-1">
                    <span
                      v-if="!webhook.enabled"
                      class="badge bg-secondary-lt text-secondary"
                    >{{ t('webhooks.disabledBadge') }}</span>
                  </div>
                </div>
                <div class="card-body">
                  <div class="mb-2 small">
                    <div class="d-flex gap-2 mb-1">
                      <span
                        class="text-muted col-3"
                      >{{ t('webhooks.cardRepoLabel') }}</span>
                      <span class="text-truncate">{{ webhook.repo_filter || t('webhooks.allReposPlaceholder') }}</span>
                    </div>
                    <div class="d-flex gap-2 mb-1">
                      <span
                        class="text-muted col-3"
                      >{{ t('webhooks.cardBranchLabel') }}</span>
                      <span>{{ webhook.branch_filter || t('webhooks.allBranchesPlaceholder') }}</span>
                    </div>
                    <div class="d-flex gap-2 mb-1">
                      <span
                        class="text-muted col-3"
                      >{{ t('webhooks.cardVmLabel') }}</span>
                      <router-link
                        v-if="webhook.host_id"
                        :to="`/hosts/${webhook.host_id}`"
                        class="text-truncate text-decoration-none"
                      >
                        {{ webhook.host_name || webhook.host_id }}
                      </router-link>
                      <span
                        v-else
                        class="text-truncate"
                      >{{ webhook.host_name || webhook.host_id }}</span>
                    </div>
                    <div class="d-flex gap-2 mb-1">
                      <span
                        class="text-muted col-3"
                      >{{ t('webhooks.cardTaskLabel') }}</span>
                      <code class="small text-truncate">{{ webhook.custom_task_id }}</code>
                    </div>
                  </div>
                  <div
                    v-if="webhook.last_execution"
                    class="mt-2 pt-2 border-top small"
                  >
                    <span class="text-muted">{{ t('webhooks.lastExecutionLabel') }}</span>
                    <span
                      class="ms-1 badge"
                      :class="execStatusBadge(webhook.last_execution.status || '')"
                    >{{ commandStatusLabel(webhook.last_execution.status) }}</span>
                    <span class="ms-1 text-muted">{{ formatRelative(webhook.last_execution.triggered_at || '') }}</span>
                  </div>
                  <div
                    v-else
                    class="mt-2 pt-2 border-top small text-muted"
                  >
                    {{ t('webhooks.neverTriggeredLabel') }}
                  </div>
                </div>
                <div class="card-footer d-flex gap-2">
                  <router-link
                    :to="`/git-webhooks/${webhook.id}`"
                    class="btn btn-sm btn-outline-primary"
                  >
                    {{ t('webhooks.detailsButton') }}
                  </router-link>
                  <button
                    type="button"
                    class="btn btn-sm"
                    @click="openEditWebhook(webhook)"
                  >
                    {{ t('webhooks.editButton') }}
                  </button>
                  <button
                    type="button"
                    class="btn btn-sm"
                    :class="webhook.enabled ? 'btn-outline-warning' : 'btn-outline-success'"
                    @click="toggleWebhook(webhook)"
                  >
                    {{ webhook.enabled ? t('webhooks.disableButton') : t('webhooks.enableButton') }}
                  </button>
                  <button
                    type="button"
                    :title="t('common.delete')"
                    :aria-label="t('common.delete')"
                    class="btn btn-icon btn-sm btn-ghost-danger ms-auto"
                    @click="confirmDeleteWebhook(webhook)"
                  >
                    <IconTrash :size="14" />
                  </button>
                </div>
              </div>
            </div>
          </div>

          <ListFooter
            v-bind="webhooksFooter"
            class="border-0 bg-transparent px-0"
            manual
            @select="setWebhooksPage"
            @more="moreWebhooks"
          />

          <WebhookExecutionList
            class="mt-4"
            :executions="recentWebhookExecutions"
            kind="webhook"
            :title="t('webhooks.recentWebhookExecutionsTitle')"
            :empty-text="t('webhooks.noExecutionKnownTitle')"
          />
        </template>
      </template>

      <template #trackers>
        <LoadingSkeleton
          v-if="loadingTrackers && !trackers.length"
          variant="card"
          :lines="3"
        />

        <div
          v-else-if="trackers.length === 0"
          class="card"
        >
          <div class="card-body">
            <EmptyState
              :icon="IconActivity"
              :title="t('webhooks.noTrackerConfiguredTitle')"
              :subtitle="t('webhooks.noTrackerConfiguredSubtitle')"
              :cta-label="t('webhooks.createFirstTrackerButton')"
              @cta="openCreateTracker"
            />
          </div>
        </div>

        <template v-else>
          <div class="row row-cards">
            <div
              v-for="tracker in pagedTrackers"
              :key="tracker.id"
              class="col-md-6 col-xl-4"
            >
              <div
                class="card h-100"
                :class="{ 'opacity-50': !tracker.enabled }"
              >
                <div class="card-header">
                  <div class="d-flex align-items-center gap-2 flex-grow-1 min-w-0">
                    <!-- Type badge -->
                    <span
                      v-if="tracker.tracker_type === 'docker'"
                      class="badge bg-cyan-lt text-cyan"
                    >docker</span>
                    <span
                      v-else
                      class="badge"
                      :class="providerBadge(tracker.provider)"
                    >{{ tracker.provider }}</span>
                    <span class="fw-medium text-truncate">{{ tracker.name }}</span>
                  </div>
                  <div class="ms-auto">
                    <span
                      v-if="!tracker.enabled"
                      class="badge bg-secondary-lt text-secondary"
                    >{{ t('webhooks.disabledBadge') }}</span>
                  </div>
                </div>
                <div class="card-body">
                  <div class="mb-2 small">
                    <!-- Docker tracker info -->
                    <template v-if="tracker.tracker_type === 'docker'">
                      <div class="d-flex gap-2 mb-1">
                        <span
                          class="text-muted col-3"
                        >{{ t('webhooks.cardImageLabel') }}</span>
                        <code class="text-truncate">{{ tracker.docker_image }}:{{ tracker.docker_tag || 'latest' }}</code>
                      </div>
                      <div
                        v-if="tracker.repo_owner && tracker.repo_name"
                        class="d-flex gap-2 mb-1"
                      >
                        <span
                          class="text-muted col-3"
                        >{{ t('webhooks.cardRepoLabel') }}</span>
                        <a
                          :href="repoURL(tracker)"
                          target="_blank"
                          class="link-primary text-truncate"
                        >{{ tracker.repo_owner }}/{{ tracker.repo_name }}</a>
                      </div>
                    </template>
                    <!-- Git tracker info -->
                    <template v-else>
                      <div class="d-flex gap-2 mb-1">
                        <span
                          class="text-muted col-3"
                        >{{ t('webhooks.cardRepoLabel') }}</span>
                        <a
                          :href="repoURL(tracker)"
                          target="_blank"
                          class="link-primary text-truncate"
                        >{{ tracker.repo_owner }}/{{ tracker.repo_name }}</a>
                      </div>
                    </template>
                    <template v-if="tracker.host_id && tracker.update_action === 'compose' && tracker.compose_project">
                      <div class="d-flex gap-2 mb-1">
                        <span
                          class="text-muted col-3"
                        >{{ t('webhooks.cardVmLabel') }}</span>
                        <router-link
                          :to="`/hosts/${tracker.host_id}`"
                          class="text-truncate text-decoration-none"
                        >
                          {{ tracker.host_name || tracker.host_id }}
                        </router-link>
                      </div>
                      <div class="d-flex gap-2 mb-1">
                        <span
                          class="text-muted col-3"
                        >{{ t('webhooks.cardComposeLabel') }}</span>
                        <code class="small text-truncate">{{ tracker.compose_project }}{{ tracker.compose_service ? ' / ' + tracker.compose_service : '' }}</code>
                      </div>
                    </template>
                    <template v-else-if="tracker.host_id && tracker.custom_task_id">
                      <div class="d-flex gap-2 mb-1">
                        <span
                          class="text-muted col-3"
                        >{{ t('webhooks.cardVmLabel') }}</span>
                        <router-link
                          :to="`/hosts/${tracker.host_id}`"
                          class="text-truncate text-decoration-none"
                        >
                          {{ tracker.host_name || tracker.host_id }}
                        </router-link>
                      </div>
                      <div class="d-flex gap-2 mb-1">
                        <span
                          class="text-muted col-3"
                        >{{ t('webhooks.cardTaskLabel') }}</span>
                        <code class="small text-truncate">{{ tracker.custom_task_id }}</code>
                      </div>
                    </template>
                    <template v-else>
                      <div class="d-flex gap-2 mb-1">
                        <span
                          class="text-muted col-3"
                        >{{ t('webhooks.modeLabel') }}</span>
                        <span class="badge bg-blue-lt text-blue">{{ t('webhooks.monitoringOnlyBadge') }}</span>
                      </div>
                    </template>
                    <div
                      v-if="tracker.last_release_tag"
                      class="d-flex gap-2 mb-1"
                    >
                      <span
                        class="text-muted col-3"
                      >{{ t('webhooks.cardLastLabel') }}</span>
                      <span class="badge bg-success-lt text-success">{{ tracker.last_release_tag }}</span>
                    </div>
                    <div class="d-flex gap-2 mb-1">
                      <span
                        class="text-muted col-3"
                      >{{ t('webhooks.cardCheckedLabel') }}</span>
                      <span>{{ formatDateOnly(tracker.last_checked_at || tracker.last_triggered_at || tracker.last_execution?.triggered_at) }}</span>
                    </div>
                    <div
                      v-if="Number(tracker.cooldown_hours || 0) > 0"
                      class="d-flex gap-2 mb-1"
                    >
                      <span
                        class="text-muted col-3"
                      >{{ t('webhooks.cooldownLabel') }}</span>
                      <span>{{ `${tracker.cooldown_hours}h` }}</span>
                    </div>
                  </div>
                  <div class="mt-2 pt-2 border-top small">
                    <div
                      v-if="isCooldownActive(tracker)"
                      class="mb-2"
                    >
                      <span
                        class="badge bg-warning-lt text-warning"
                        :title="t('webhooks.plannedDeploymentTooltip', { eta: cooldownEtaLabel(tracker) })"
                      >{{ t('webhooks.cooldownActiveLabel', { remaining: cooldownRemainingLabel(tracker) }) }}</span>
                    </div>
                    <template v-if="tracker.last_execution">
                      <span class="text-muted">{{ t('webhooks.lastExecutionLabel') }}</span>
                      <span
                        class="ms-1 badge"
                        :class="execStatusBadge(tracker.last_execution.status || '')"
                      >{{ commandStatusLabel(tracker.last_execution.status) }}</span>
                      <span class="ms-1 text-muted">{{ formatRelative(tracker.last_execution.triggered_at || '') }}</span>
                    </template>
                    <template v-else-if="tracker.last_checked_at">
                      <span class="text-muted">{{ t('webhooks.lastCheckedRelativeLabel', { relative: formatRelative(tracker.last_checked_at) }) }}</span>
                      <span
                        v-if="tracker.last_error"
                        class="ms-1 badge bg-danger-lt text-danger"
                        :title="(tracker.last_error as string)"
                      >{{ t('webhooks.errorBadgeWord') }}</span>
                      <span
                        v-else-if="!tracker.last_release_tag && tracker.tracker_type !== 'docker'"
                        class="ms-1 badge bg-warning-lt text-warning"
                      >{{ t('webhooks.noReleaseFoundBadge') }}</span>
                    </template>
                    <template v-else>
                      <span class="text-muted">{{ t('webhooks.awaitingFirstCheckLabel') }}</span>
                    </template>
                  </div>
                </div>
                <div class="card-footer d-flex gap-2">
                  <router-link
                    :to="`/release-trackers/${tracker.id}`"
                    class="btn btn-sm btn-outline-primary"
                  >
                    {{ t('webhooks.detailsButton') }}
                  </router-link>
                  <button
                    type="button"
                    class="btn btn-sm"
                    @click="openEditTracker(tracker)"
                  >
                    {{ t('webhooks.editButton') }}
                  </button>
                  <button
                    type="button"
                    class="btn btn-icon btn-sm btn-ghost-secondary"
                    :title="t('webhooks.checkNowButton')"
                    :aria-label="t('webhooks.checkNowButton')"
                    @click="checkNow(tracker)"
                  >
                    <IconRefresh :size="14" />
                  </button>
                  <button
                    type="button"
                    class="btn btn-sm"
                    :class="tracker.enabled ? 'btn-outline-warning' : 'btn-outline-success'"
                    @click="toggleTracker(tracker)"
                  >
                    {{ tracker.enabled ? t('webhooks.disableButton') : t('webhooks.enableButton') }}
                  </button>
                  <button
                    type="button"
                    :title="t('common.delete')"
                    :aria-label="t('common.delete')"
                    class="btn btn-icon btn-sm btn-ghost-danger ms-auto"
                    @click="confirmDeleteTracker(tracker)"
                  >
                    <IconTrash :size="14" />
                  </button>
                </div>
              </div>
            </div>
          </div>

          <ListFooter
            v-bind="trackersFooter"
            class="border-0 bg-transparent px-0"
            manual
            @select="setTrackersPage"
            @more="moreTrackers"
          />

          <WebhookExecutionList
            class="mt-4"
            :executions="recentTrackerExecutions"
            kind="tracker"
            :title="t('webhooks.recentTrackerExecutionsTitle')"
            :empty-text="t('webhooks.noExecutionKnownTitle')"
            logs-mode="inline"
            @open-logs="openTrackerLogs"
          />

          <div class="mt-3">
            <CommandLogPanel
              :command="selectedTrackerCmd"
              :show="showTrackerConsole"
              :title="t('webhooks.consoleLiveTitle')"
              :empty-text="t('webhooks.selectLogsInRecentExecutionsHint')"
              @close="closeTrackerLogs"
              @open="showTrackerConsole = true"
            />
          </div>
        </template>
      </template>
    </EntityTabShell>

    <WebhookModal
      :visible="showWebhookModal"
      mode="webhook"
      :item="editingWebhook"
      :hosts="hosts"
      :saving="saving"
      :error="modalError"
      @close="closeWebhookModal"
      @submit="saveWebhook"
    />

    <WebhookModal
      :visible="showTrackerModal"
      mode="tracker"
      :item="editingTracker"
      :hosts="hosts"
      :saving="saving"
      :error="modalError"
      :prefill-docker-image="prefillDockerImage"
      :prefill-docker-tag="prefillDockerTag"
      :prefill-compose-project="prefillComposeProject"
      @close="closeTrackerModal"
      @submit="saveTracker"
    />

    <TrackableContainersModal
      :visible="showDiscoverModal"
      @close="showDiscoverModal = false"
      @created="onBulkCreated"
    />

    <template v-if="newWebhookSecret">
      <div
        ref="secretModalRef"
        class="modal modal-blur fade show d-block"
        role="dialog"
        aria-modal="true"
      >
        <div class="modal-dialog modal-md modal-dialog-scrollable modal-fullscreen-sm-down">
          <div class="modal-content">
            <div class="modal-header">
              <h5 class="modal-title">
                {{ t('webhooks.webhookCreatedTitle') }}
              </h5>
            </div>
            <div class="modal-body">
              <div class="alert alert-warning">
                {{ t('webhooks.copySecretNowWarning') }}
              </div>
              <WebhookUrlCard
                :webhook-id="newWebhookId"
                :secret="newWebhookSecret"
                :initial-secret="true"
              />
            </div>
            <div class="modal-footer">
              <button
                type="button"
                class="btn btn-primary"
                @click="closeSecretModal"
              >
                {{ t('webhooks.copiedSecretButton') }}
              </button>
            </div>
          </div>
        </div>
      </div>
      <div class="modal-backdrop fade show" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import PageHeader from '../shared/ui/PageHeader.vue'
import { useGitWebhooksPage } from '../composables/useGitWebhooksPage'
import { commandStatusLabel } from '../utils/commandStatus'
import { IconActivity, IconGitBranch, IconPlus, IconRefresh, IconSearch, IconTrash } from '@tabler/icons-vue'
import EmptyState from '../components/EmptyState.vue'
import EntityTabShell, { type EntityTab } from '../components/EntityTabShell.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import WebhookUrlCard from '../components/webhooks/WebhookUrlCard.vue'
import WebhookExecutionList from '../components/webhooks/WebhookExecutionList.vue'
import WebhookModal from '../components/webhooks/WebhookModal.vue'
import TrackableContainersModal from '../components/webhooks/TrackableContainersModal.vue'
import CommandLogPanel from '../components/host/CommandLogPanel.vue'
import { useModalChrome } from '../composables/useModalChrome'
import ListFooter from '../shared/ui/ListFooter.vue'
import { usePagination } from '../composables/usePagination'

const { t } = useI18n()

const {
  activeTab,
  hosts,
  error,
  saving,
  modalError,
  webhooks,
  loadingWebhooks,
  showWebhookModal,
  editingWebhook,
  newWebhookSecret,
  newWebhookId,
  trackers,
  loadingTrackers,
  showTrackerModal,
  editingTracker,
  prefillDockerImage,
  prefillDockerTag,
  prefillComposeProject,
  recentWebhookExecutions,
  recentTrackerExecutions,
  openCreateWebhook,
  openEditWebhook,
  closeWebhookModal,
  saveWebhook,
  toggleWebhook,
  confirmDeleteWebhook,
  closeSecretModal,
  openCreateTracker,
  openEditTracker,
  closeTrackerModal,
  saveTracker,
  toggleTracker,
  checkNow,
  confirmDeleteTracker,
  loadTrackers,
  repoURL,
  providerBadge,
  execStatusBadge,
  formatRelative,
  formatDateOnly,
  isCooldownActive,
  cooldownRemainingLabel,
  cooldownEtaLabel,
  selectedTrackerCmd,
  showTrackerConsole,
  closeTrackerLogs,
  openTrackerLogs,
} = useGitWebhooksPage()

const { pagedItems: pagedWebhooks, footer: webhooksFooter, setPage: setWebhooksPage, nextPage: moreWebhooks } = usePagination({
  items: webhooks,
  pageSize: 25,
  allFromTablet: true,
})
const { pagedItems: pagedTrackers, footer: trackersFooter, setPage: setTrackersPage, nextPage: moreTrackers } = usePagination({
  items: trackers,
  pageSize: 25,
  allFromTablet: true,
})

// No dismiss affordance by design — the secret is shown once, and the
// only way out is the "copied the secret" button, so ESC/backdrop
// close must stay disabled (persistent: true).
const secretModalRef = ref<HTMLElement | null>(null)
useModalChrome(secretModalRef, () => !!newWebhookSecret.value, { persistent: true })

const showDiscoverModal = ref(false)

const webhookTabs = computed<EntityTab[]>(() => [
  {
    key: 'webhooks',
    label: t('webhooks.incomingWebhooksTab'),
    badges: webhooks.value.length
      ? [{ value: webhooks.value.length, badgeClass: 'badge bg-azure-lt text-azure ms-1' }]
      : [],
  },
  {
    key: 'trackers',
    label: t('webhooks.versionTrackingTab'),
    badges: trackers.value.length
      ? [{ value: trackers.value.length, badgeClass: 'badge bg-azure-lt text-azure ms-1' }]
      : [],
  },
])

async function onBulkCreated(): Promise<void> {
  await loadTrackers()
}
</script>
