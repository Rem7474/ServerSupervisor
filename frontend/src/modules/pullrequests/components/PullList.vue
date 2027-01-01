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
          v-for="p in pagedPulls"
          :key="p.id"
          class="flex-row cursor-pointer"
          data-test="pull"
          @click="emit('open', p.id)"
        >
          <td
            v-if="exam"
            class="d-none d-xl-table-cell"
          >
            <VulnPriorityBadge
              v-if="p.priority"
              :priority="p.priority"
            />
          </td>
          <td class="flex-fill overflow-hidden">
            <div class="d-flex align-items-start gap-2">
              <button
                type="button"
                class="flex-fill border-0 bg-transparent p-0 text-start text-reset fw-medium text-break"
                data-test="pull-open"
                aria-haspopup="dialog"
                @click.stop="emit('open', p.id)"
              >
                {{ p.title }}
              </button>
              <VulnPriorityBadge
                v-if="exam && p.priority"
                :priority="p.priority"
                class="d-xl-none flex-shrink-0"
              />
            </div>
            <div class="small text-secondary text-break">
              {{ p.repository }} #{{ p.number }} · {{ p.author }}<span class="d-xl-none"> · {{ formatRelativeTime(p.created_at) }}</span>
            </div>
            <!-- The versions are in the title or one tap away. -->
            <div class="d-xl-none d-flex flex-wrap align-items-start gap-1 mt-1">
              <span
                class="badge"
                :class="ciBadge(p.ci_state).class"
              ><span class="visually-hidden">{{ t('pullrequests.checks') }} : </span>{{ ciBadge(p.ci_state).text }}</span>
              <PullExam
                v-if="exam && (p.check || missingExam(p))"
                :pull="p"
              />
              <span
                v-if="p.updates_read === 'not_read'"
                class="small text-warning"
              >{{ t('pullrequests.notRead') }}</span>
              <PullFlags :pull="p" />
            </div>
            <div class="d-none d-xl-block">
              <PullFlags
                :pull="p"
                class="mt-1"
              />
            </div>
          </td>
          <td
            class="d-none d-xl-table-cell text-break"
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
            class="d-none d-xl-table-cell"
          >
            <PullExam :pull="p" />
          </td>
          <td class="d-none d-xl-table-cell">
            <span
              class="badge"
              :class="ciBadge(p.ci_state).class"
              :title="t('pullrequests.checks')"
            >{{ ciBadge(p.ci_state).text }}</span>
          </td>
          <td
            class="d-none d-xl-table-cell text-secondary text-nowrap"
            :title="formatDateTime(p.created_at)"
          >
            {{ formatRelativeTime(p.created_at) }}
          </td>
        </tr>
      </tbody>
    </table>
    <ListFooter
      v-bind="footer"
      @select="setPage"
      @more="nextPage"
    />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconGitPullRequest } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import ListFooter from '../../../shared/ui/ListFooter.vue'
import { usePagination } from '../../../composables/usePagination'
import { formatRelativeTime } from '../../../composables/useDateFormatter'
import type { GitPullRequest } from '../../../types/generated'
import { formatDateTime } from '../../../utils/formatters'
import { VulnPriorityBadge } from '../../vulnwatch/public'
import { ciBadge, missingExam, updatesSummary } from '../lib/pullrequests'
import PullExam from './PullExam.vue'
import PullFlags from './PullFlags.vue'

const props = defineProps<{
  pulls: GitPullRequest[]
  filtered: boolean
  /** Priority and examination are shown. */
  exam: boolean
  /** Changes with the filters: the list goes back to its start. */
  resetKey?: string
}>()
const emit = defineEmits<{ open: [id: number]; clear: [] }>()

const { t } = useI18n()
const { pagedItems: pagedPulls, footer, setPage, nextPage } = usePagination({
  items: computed(() => props.pulls),
  pageSize: 25,
  allFromTablet: true,
  resetOn: [() => props.resetKey],
})
</script>

