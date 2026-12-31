<template>
  <div class="card">
    <EmptyState
      v-if="!pulls.length && filtered"
      :title="t('pullrequests.noMatch')"
      :cta-label="t('pullrequests.clearFilters')"
      data-test="no-match"
      @cta="emit('clear')"
    />
    <EmptyState
      v-else-if="!pulls.length"
      :icon="IconGitPullRequest"
      :title="t('pullrequests.noneOpen')"
    />
    <table
      v-else
      class="table table-hover table-vcenter card-table table-mobile-xl"
    >
      <thead>
        <tr>
          <th
            v-if="exam"
            >
            {{ t('pullrequests.priority') }}
          </th>
          <th>{{ t('pullrequests.pullRequest') }}</th>
          <th>
            {{ t('pullrequests.updates') }}
          </th>
          <th
            v-if="exam"
          >
            {{ t('pullrequests.exam') }}
          </th>
          <th>
            {{ t('pullrequests.checks') }}
          </th>
          <th>
            {{ t('pullrequests.opened') }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="p in pulls"
          :key="p.id"
          class="flex-row flex-wrap cursor-pointer"
          data-test="pull"
          @click="emit('open', p.id)"
        >
          <td
            v-if="exam"
            class="col-3 col-xl-auto text-end text-xl-start"
          >
            <VulnPriorityBadge
              v-if="p.priority"
              :priority="p.priority"
            />
          </td>
          <td class="order-first col-9 col-xl-auto">
            <button
              type="button"
              class="btn btn-link d-block w-100 p-0 text-start text-wrap text-reset text-decoration-none fw-medium text-break"
              data-test="pull-open"
              aria-haspopup="dialog"
              @click.stop="emit('open', p.id)"
            >
              {{ p.title }}
            </button>
            <div class="small text-secondary text-break">
              {{ p.repository }} #{{ p.number }} · {{ p.author }}
            </div>
            <PullFlags :pull="p" />
          </td>
          <td
            class="col-12 col-xl-auto text-break"
            :class="{ 'd-none d-xl-table-cell': !updatesSummary(p) && p.updates_read !== 'not_read' }"
          >
            <span v-if="updatesSummary(p)">{{ updatesSummary(p) }}</span>
            <span
              v-if="p.updates_read === 'not_read'"
              class="d-block small text-warning"
            >{{ t('pullrequests.notRead') }}</span>
            <span
              v-else-if="!updatesSummary(p)"
              class="text-secondary"
            >—</span>
          </td>
          <td
            v-if="exam"
            class="col-12 col-xl-auto"
            :class="{ 'd-none d-xl-table-cell': !p.check && !missingExam(p) }"
          >
            <PullExam :pull="p" />
          </td>
          <td class="col-6 col-xl-auto">
            <span
              class="badge"
              :class="ciBadge(p.ci_state).class"
              :title="t('pullrequests.checks')"
            >{{ ciBadge(p.ci_state).text }}</span>
          </td>
          <td
            class="col-6 col-xl-auto text-end text-xl-start text-secondary text-nowrap"
            :title="formatDateTime(p.created_at)"
          >
            {{ formatRelativeTime(p.created_at) }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconGitPullRequest } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import { formatRelativeTime } from '../../../composables/useDateFormatter'
import type { GitPullRequest } from '../../../types/generated'
import { formatDateTime } from '../../../utils/formatters'
import { VulnPriorityBadge } from '../../vulnwatch/public'
import { ciBadge, missingExam, updatesSummary } from '../lib/pullrequests'
import PullExam from './PullExam.vue'
import PullFlags from './PullFlags.vue'

defineProps<{
  pulls: GitPullRequest[]
  filtered: boolean
  /** Priority and examination are shown. */
  exam: boolean
}>()
const emit = defineEmits<{ open: [id: number]; clear: [] }>()

const { t } = useI18n()
</script>

