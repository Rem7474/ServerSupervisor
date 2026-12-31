<template>
  <div
    v-if="unread.length"
    class="alert alert-warning d-flex flex-wrap align-items-center gap-2"
    role="status"
    data-test="unread"
  >
    <span class="me-auto">{{ t('pullrequests.unreadRepositories', { n: unread.length }, unread.length) }}</span>
    <router-link
      v-if="can('pullrequests.manage')"
      :to="CONNECTIONS"
      class="btn btn-sm"
    >
      {{ t('pullrequests.seeRepositories') }}
    </router-link>
  </div>
  <div
    v-if="exam && overview.waiting > 0"
    class="alert alert-warning"
    role="status"
    data-test="waiting"
  >
    {{ t('pullrequests.waiting', { n: overview.waiting }, overview.waiting) }}
  </div>
  <div
    v-if="!overview.repositories.length"
    class="card"
  >
    <EmptyState
      :icon="IconGitPullRequest"
      :title="t('pullrequests.noRepository')"
      :subtitle="can('pullrequests.manage') ? t('pullrequests.noRepositoryHint') : ''"
      :cta-label="can('pullrequests.manage') ? t('pullrequests.openConnections') : ''"
      :cta-to="CONNECTIONS"
    />
  </div>
  <template v-else>
    <div class="d-flex flex-wrap align-items-center gap-2 mb-3">
      <div
        class="btn-group scopes"
        role="group"
        :aria-label="t('pullrequests.show')"
      >
        <button
          v-for="s in list.scopes.value"
          :key="s"
          type="button"
          class="btn"
          :class="{ active: list.scope.value === s }"
          :aria-pressed="list.scope.value === s"
          @click="list.scope.value = s"
        >
          {{ t(`pullrequests.scope.${s}`) }}
          <span
            v-if="exam"
            class="badge bg-secondary-lt text-secondary ms-1"
            data-test="count"
          >{{ list.count(s) }}</span>
        </button>
      </div>
      <select
        v-model="list.repository.value"
        class="form-select filter"
        :aria-label="t('pullrequests.repository')"
      >
        <option value="">
          {{ t('pullrequests.allRepositories') }}
        </option>
        <option
          v-for="name in list.repositories.value"
          :key="name"
          :value="name"
        >
          {{ name }}
        </option>
      </select>
      <select
        v-model="list.author.value"
        class="form-select filter"
        :aria-label="t('pullrequests.author')"
      >
        <option value="">
          {{ t('pullrequests.allAuthors') }}
        </option>
        <option
          v-for="name in list.authors.value"
          :key="name"
          :value="name"
        >
          {{ name }}
        </option>
      </select>
      <span class="ms-auto text-secondary small">
        <template v-if="overview.refreshing">{{ t('pullrequests.reading') }}</template>
        <template v-else-if="lastRead">{{ t('pullrequests.readAgo', { when: formatRelativeTime(lastRead) }) }}</template>
      </span>
      <button
        v-if="can('pullrequests.manage')"
        type="button"
        class="btn refresh"
        :disabled="overview.refreshing || refresh.isPending.value"
        :aria-label="t('pullrequests.refresh')"
        :title="t('pullrequests.refresh')"
        data-test="refresh"
        @click="refresh.mutate()"
      >
        <IconRefresh
          :size="16"
          class="me-sm-2"
          aria-hidden="true"
        />
        <span class="d-none d-sm-inline">{{ t('pullrequests.refresh') }}</span>
      </button>
    </div>
    <div
      v-if="refreshError"
      class="alert alert-danger"
      role="alert"
    >
      {{ refreshError }}
    </div>
    <PullList
      :pulls="list.visible.value"
      :exam="exam"
      :filtered="list.filtered.value"
      @open="(id) => emit('open', id)"
      @clear="list.clear"
    />
  </template>
</template>

<script setup lang="ts">
import { computed, toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconGitPullRequest, IconRefresh } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import { formatRelativeTime } from '../../../composables/useDateFormatter'
import { can } from '../../../shared/auth'
import type { GitOverview, GitPullRequest } from '../../../types/generated'
import { usePullList } from '../lib/usePullList'
import { useRefresh } from '../queries'
import { errorText } from '../lib/pullrequests'
import PullList from './PullList.vue'

const props = defineProps<{ overview: GitOverview; pulls: GitPullRequest[] }>()
const emit = defineEmits<{ open: [id: number] }>()

const CONNECTIONS = '/settings?tab=integrations'
const { t } = useI18n()
// The examination means something once Claude can see a repository.
const exam = computed(() => props.overview.repositories.some((r) => r.claude_visible))
const list = usePullList(toRef(props, 'pulls'), exam)
const refresh = useRefresh()
const refreshError = computed(() => errorText(refresh.error.value, 'refresh'))
const unread = computed(() => props.overview.repositories.filter((r) => r.last_error_reason))
// The oldest read of those that answer; the others have their own warning.
const lastRead = computed(() => props.overview.repositories
  .filter((r) => !r.last_error_reason).map((r) => r.last_read_at).filter(Boolean).sort()[0])
</script>

<style scoped>
.filter {
  width: auto;
  max-width: 100%;
}

/* Phone: scope, read time and refresh on the first line, then one select per line. */
@media (max-width: 575.98px) {
  /* Wraps onto a second line rather than clipping the last choice at 320 px. */
  .scopes {
    width: 100%;
    flex-wrap: wrap;
    gap: 0.25rem;
  }

  .scopes .btn {
    flex: 1 1 auto;
    min-height: 2.75rem;
    padding-inline: 0.5rem;
    border-radius: var(--tblr-border-radius) !important;
  }

  .filter {
    order: 1;
    width: 100%;
  }

  .refresh {
    min-width: 2.75rem;
    min-height: 2.75rem;
    padding-inline: 0;
  }
}
</style>
