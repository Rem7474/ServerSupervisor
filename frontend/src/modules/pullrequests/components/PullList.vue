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
      class="table table-hover table-vcenter card-table pull-table"
      :class="{ 'with-exam': exam }"
    >
      <thead>
        <tr>
          <th
            v-if="exam"
            class="col-priority"
          >
            {{ t('pullrequests.priority') }}
          </th>
          <th>{{ t('pullrequests.pullRequest') }}</th>
          <th class="col-updates">
            {{ t('pullrequests.updates') }}
          </th>
          <th
            v-if="exam"
            class="col-exam"
          >
            {{ t('pullrequests.exam') }}
          </th>
          <th class="col-ci">
            {{ t('pullrequests.checks') }}
          </th>
          <th class="col-opened">
            {{ t('pullrequests.opened') }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="p in pulls"
          :key="p.id"
          class="pull-row cursor-pointer"
          data-test="pull"
          @click="emit('open', p.id)"
        >
          <td
            v-if="exam"
            class="cell-priority"
          >
            <VulnPriorityBadge
              v-if="p.priority"
              :priority="p.priority"
            />
          </td>
          <td class="cell-title">
            <button
              type="button"
              class="pull-open fw-medium text-break"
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
          <td class="cell-updates text-break">
            <span v-if="updatesSummary(p)">{{ updatesSummary(p) }}</span>
            <span
              v-if="p.updates_read === 'not_read'"
              class="d-block small text-warning"
            >{{ t('pullrequests.notRead') }}</span>
            <span
              v-else-if="!updatesSummary(p)"
              class="text-secondary no-update"
            >—</span>
          </td>
          <td
            v-if="exam"
            class="cell-exam"
          >
            <PullExam :pull="p" />
          </td>
          <td class="cell-ci">
            <span
              class="badge"
              :class="ciBadge(p.ci_state).class"
              :title="t('pullrequests.checks')"
            >{{ ciBadge(p.ci_state).text }}</span>
          </td>
          <td
            class="cell-opened text-secondary"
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
import { ciBadge, updatesSummary } from '../lib/pullrequests'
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

<style scoped>
.pull-table {
  table-layout: fixed;
}

.col-updates {
  width: 28%;
}

.col-ci,
.col-opened {
  width: 9rem;
}

.col-priority {
  width: 6rem;
}

.col-exam {
  width: 15rem;
}

.with-exam .col-updates {
  width: 20%;
}

.with-exam .col-ci,
.with-exam .col-opened {
  width: 7.5rem;
}

.pull-open {
  display: block;
  width: 100%;
  min-height: 2rem;
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
  text-align: left;
}

/* Below this width the sidebar leaves no room for the columns: one card per line. */
@media (max-width: 1199.98px) {
  .pull-table,
  .pull-table tbody {
    display: block;
  }

  .pull-table thead {
    display: none;
  }

  .pull-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas:
      'title priority'
      'updates updates'
      'exam exam'
      'ci opened';
    column-gap: 0.5rem;
    align-items: center;
    padding: 0.75rem 1rem;
    border-bottom: 1px solid var(--tblr-border-color);
  }

  .pull-row:last-child {
    border-bottom: 0;
  }

  /* Beats the outer padding .card-table gives the first and last cells. */
  .pull-table tr > td {
    display: block;
    padding: 0;
    border: 0;
  }

  /* A margin rather than a row gap: an empty line must leave no space. */
  .pull-table tr > td.cell-updates,
  .pull-table tr > td.cell-exam,
  .pull-table tr > td.cell-ci,
  .pull-table tr > td.cell-opened {
    margin-top: 0.5rem;
  }

  .cell-priority {
    grid-area: priority;
    align-self: start;
    text-align: right;
  }

  .cell-title {
    grid-area: title;
  }

  .cell-updates {
    grid-area: updates;
  }

  .cell-exam {
    grid-area: exam;
  }

  .pull-table tr > td.cell-updates:has(.no-update),
  .pull-table tr > td.cell-exam:has(.no-exam) {
    display: none;
  }

  .cell-ci {
    grid-area: ci;
  }

  .cell-opened {
    grid-area: opened;
    text-align: right;
  }
}
</style>
