<template>
  <div class="card">
    <div class="card-header">
      <h3 class="card-title mb-0">
        {{ t('pullrequests.trackedRepositories') }}
      </h3>
    </div>
    <div
      v-if="failure"
      class="alert alert-danger m-3 mb-0"
      role="alert"
    >
      {{ failure }}
    </div>
    <EmptyState
      v-if="!overview.repositories.length"
      :icon="IconGitPullRequest"
      :title="t('pullrequests.noRepository')"
    />
    <div
      v-else
      class="list-group list-group-flush"
    >
      <div
        v-for="r in overview.repositories"
        :key="r.id"
        class="list-group-item d-flex flex-wrap align-items-center gap-2"
        data-test="repository"
      >
        <div class="me-auto text-break">
          <div>
            <a
              :href="r.html_url"
              target="_blank"
              rel="noopener noreferrer"
              class="fw-medium text-decoration-none me-2"
            >{{ r.full_name }}</a>
            <span
              v-if="r.private"
              class="badge bg-secondary-lt text-secondary"
            >{{ t('pullrequests.private') }}</span>
          </div>
          <div class="text-secondary small">
            {{ accountName(r.account_id) }}
            <template v-if="r.last_read_at">
              · {{ t('pullrequests.readAgo', { when: formatRelativeTime(r.last_read_at) }) }}
            </template>
            <template v-else>
              · {{ t('pullrequests.neverRead') }}
            </template>
          </div>
          <div class="small text-secondary">
            {{ t(`pullrequests.alertsState.${r.alerts_state}`) }}
            <a
              v-if="r.alerts_state === 'disabled'"
              :href="r.alerts_settings_url"
              target="_blank"
              rel="noopener noreferrer"
              class="text-decoration-none ms-1"
            >{{ t('pullrequests.enableAlerts') }}</a>
          </div>
          <div
            v-if="r.last_error_reason"
            class="text-danger small"
          >
            {{ reasonText(r.last_error_reason) }}
          </div>
        </div>
        <template v-if="can('pullrequests.manage')">
          <label class="form-check form-switch mb-0">
            <input
              type="checkbox"
              class="form-check-input"
              :checked="r.claude_visible"
              @change="setVisible(r, ($event.target as HTMLInputElement).checked)"
            >
            <span class="form-check-label">{{ t('pullrequests.claudeVisible') }}</span>
          </label>
          <button
            type="button"
            class="btn btn-icon btn-sm btn-ghost-danger"
            :title="t('pullrequests.stopTracking')"
            :aria-label="t('pullrequests.stopTrackingAria', { name: r.full_name })"
            data-test="remove"
            @click="remove(r)"
          >
            <IconTrash :size="16" />
          </button>
        </template>
        <span
          v-else-if="r.claude_visible"
          class="badge bg-secondary-lt text-secondary"
        >{{ t('pullrequests.claudeVisible') }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconGitPullRequest, IconTrash } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { formatRelativeTime } from '../../../composables/useDateFormatter'
import { can } from '../../../shared/auth'
import type { GitOverview, GitRepository } from '../../../types/generated'
import { errorText, reasonText } from '../lib/pullrequests'
import { useConnectionWrites } from '../queries'

const props = defineProps<{ overview: GitOverview }>()

const { t } = useI18n()
const { confirm } = useConfirmDialog()
const writes = useConnectionWrites()
const failure = ref('')

const accountName = (id: string | undefined): string =>
  props.overview.accounts.find((a) => a.id === id)?.name ?? t('pullrequests.publicAccess')

async function attempt(write: () => Promise<unknown>): Promise<void> {
  failure.value = ''
  try {
    await write()
  } catch (e: unknown) {
    failure.value = errorText(e, 'save')
  }
}

const setVisible = (r: GitRepository, visible: boolean): Promise<void> =>
  attempt(() => writes.setVisibility.mutateAsync({ id: r.id, visible }))

async function remove(r: GitRepository): Promise<void> {
  const ok = await confirm({
    title: t('pullrequests.stopTracking'),
    message: t('pullrequests.stopTrackingMessage', { name: r.full_name }),
    okLabel: t('pullrequests.stopTracking'),
    destructive: true,
  })
  if (ok) await attempt(() => writes.remove.mutateAsync(r.id))
}
</script>
