<template>
  <PullModal
    :open="id !== ''"
    :title="detail?.pull_request.title ?? t('pullrequests.pullRequest')"
    large
    @close="emit('close')"
  >
    <template v-if="detail">
      <div class="text-secondary text-break mb-2">
        {{ detail.pull_request.repository }} #{{ detail.pull_request.number }} · {{ detail.pull_request.author }}
        · {{ formatRelativeTime(detail.pull_request.created_at) }}
      </div>
      <div class="d-flex flex-wrap align-items-center gap-2 mb-3">
        <span
          v-if="detail.pull_request.state !== 'open'"
          class="badge bg-secondary-lt text-secondary"
        >{{ t(`pullrequests.state.${detail.pull_request.state === 'merged' ? 'merged' : 'closed'}`) }}</span>
        <span class="small text-secondary">{{ t('pullrequests.checks') }}</span>
        <span
          class="badge"
          :class="ciBadge(detail.pull_request.ci_state).class"
        >{{ ciBadge(detail.pull_request.ci_state).text }}</span>
        <PullFlags
          :pull="detail.pull_request"
          class="mt-0"
        />
      </div>

      <template v-if="detail.pull_request.check || detail.pull_request.to_examine">
        <h3 class="h4">
          {{ t('pullrequests.exam') }}
        </h3>
        <div
          class="mb-3"
          data-test="exam"
        >
          <PullExam :pull="detail.pull_request" />
          <template v-if="detail.pull_request.check">
            <!-- Written by a model that read strangers' pages: plain text only. -->
            <p
              class="exam-reason text-break mt-2 mb-1"
              v-text="detail.pull_request.check.reason"
            />
            <div class="small text-secondary">
              {{ t('pullrequests.examinedOn', { date: formatDateTime(detail.pull_request.check.checked_at) }) }}
            </div>
          </template>
        </div>
      </template>

      <template v-if="detail.vulnerabilities.length">
        <h3 class="h4">
          {{ t('pullrequests.linked') }}
        </h3>
        <ul class="list-unstyled mb-3">
          <li
            v-for="v in detail.vulnerabilities"
            :key="v.id"
            class="d-flex flex-wrap align-items-center gap-2 py-1"
            data-test="linked"
          >
            <VulnPriorityBadge :priority="v.priority" />
            <router-link
              :to="{ path: '/security/watch', query: { item: v.id } }"
              class="fw-medium text-decoration-none text-break linked-line"
            >
              {{ v.product }}
            </router-link>
            <span class="small text-secondary text-break">{{ v.identifiers.join(', ') }}</span>
            <VulnStatusBadge :status="v.accepted ? 'accepted' : v.status" />
          </li>
        </ul>
      </template>

      <template v-if="detail.pull_request.updates_read !== 'not_applicable'">
        <h3 class="h4">
          {{ t('pullrequests.updates') }}
        </h3>
        <div
          v-if="detail.pull_request.updates_read === 'not_read'"
          class="alert alert-warning"
          role="status"
        >
          {{ t('pullrequests.notReadHint') }}
        </div>
        <ul class="list-unstyled mb-3">
          <li
            v-for="(u, i) in detail.pull_request.updates"
            :key="i"
            class="py-1 text-break"
            data-test="update"
          >
            <span class="fw-medium">{{ u.package }}</span>
            <span class="ms-2">{{ versions(u) }}</span>
            <span
              v-if="u.scope !== 'unknown'"
              class="badge bg-secondary-lt text-secondary ms-2"
            >{{ t(`pullrequests.dependency.${u.scope}`) }}</span>
          </li>
        </ul>
      </template>

      <h3 class="h4">
        {{ t('pullrequests.alerts') }}
      </h3>
      <p
        v-if="!detail.alerts.length"
        class="text-secondary"
        data-test="no-alert"
      >
        {{ t(`pullrequests.alertsEmpty.${alertsState}`) }}
      </p>
      <ul
        v-else
        class="list-unstyled mb-3"
      >
        <li
          v-for="a in detail.alerts"
          :key="a.number"
          class="py-1 text-break"
          data-test="alert"
        >
          <span
            class="badge me-2"
            :class="severityBadge(a.severity).class"
          >{{ severityBadge(a.severity).text }}</span>
          <a
            :href="a.html_url"
            target="_blank"
            rel="noopener noreferrer"
            class="fw-medium text-decoration-none"
          >{{ a.package }}</a>
          <span class="ms-2 text-secondary">
            {{ a.identifiers[0] }}
            <template v-if="a.fixed_version">· {{ t('pullrequests.fixedIn', { version: a.fixed_version }) }}</template>
          </span>
          <div class="small text-secondary">
            {{ a.summary }}
          </div>
        </li>
      </ul>

      <h3 class="h4">
        {{ t('pullrequests.description') }}
      </h3>
      <!-- Written by strangers: plain text only. -->
      <div
        v-if="detail.body"
        class="pull-body border rounded p-2 small"
        data-test="body"
        role="region"
        :aria-label="t('pullrequests.description')"
        tabindex="0"
        v-text="detail.body"
      />
      <p
        v-else
        class="text-secondary"
      >
        {{ t('pullrequests.noDescription') }}
      </p>
      <p
        v-if="detail.body_truncated"
        class="small text-secondary mt-1 mb-0"
      >
        {{ t('pullrequests.bodyTruncated') }}
      </p>
    </template>
    <div
      v-else-if="error"
      class="alert alert-danger mb-0"
      role="alert"
    >
      {{ error }}
    </div>
    <LoadingSkeleton
      v-else
      variant="list"
    />
    <template #footer>
      <button
        type="button"
        class="btn me-auto"
        @click="emit('close')"
      >
        {{ t('common.close') }}
      </button>
      <a
        v-if="detail"
        :href="detail.pull_request.html_url"
        target="_blank"
        rel="noopener noreferrer"
        class="btn btn-primary"
      >
        <IconExternalLink
          :size="16"
          class="icon"
          aria-hidden="true"
        />
        {{ t('pullrequests.openOnGitHub') }}
      </a>
    </template>
  </PullModal>
</template>

<script setup lang="ts">
import { computed, toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconExternalLink } from '@tabler/icons-vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { formatRelativeTime } from '../../../composables/useDateFormatter'
import type { GitRepository } from '../../../types/generated'
import { formatDateTime } from '../../../utils/formatters'
import { VulnPriorityBadge, VulnStatusBadge } from '../../vulnwatch/public'
import { ciBadge, errorText, severityBadge, versions } from '../lib/pullrequests'
import { usePull } from '../queries'
import PullExam from './PullExam.vue'
import PullFlags from './PullFlags.vue'
import PullModal from './PullModal.vue'

const props = defineProps<{
  /** Empty while nothing is open. */
  id: string
  repositories: GitRepository[]
}>()
const emit = defineEmits<{ close: [] }>()

const { t } = useI18n()
const query = usePull(toRef(props, 'id'))
const detail = computed(() => query.data.value)
const error = computed(() => errorText(query.error.value, 'load'))
const alertsState = computed(() =>
  props.repositories.find((r) => r.id === detail.value?.pull_request.repository_id)?.alerts_state ?? 'unknown')
</script>

<style scoped>
.exam-reason {
  white-space: pre-wrap;
}

.linked-line {
  display: inline-flex;
  min-height: 2rem;
  align-items: center;
}

.pull-body {
  max-height: 20rem;
  overflow: auto;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
