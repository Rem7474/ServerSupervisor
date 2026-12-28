<template>
  <div class="card">
    <EmptyState
      v-if="!items.length && filtered"
      :title="t('vulnwatch.noMatch')"
      :cta-label="t('vulnwatch.clearFilters')"
      data-test="no-match"
      @cta="emit('clear')"
    />
    <EmptyState
      v-else-if="!items.length"
      :title="t('vulnwatch.noneOpen')"
      :subtitle="t('vulnwatch.noneOpenHint')"
    />
    <table
      v-else
      class="table table-vcenter card-table vuln-table"
    >
      <thead>
        <tr>
          <th class="col-priority">
            {{ t('vulnwatch.priority') }}
          </th>
          <th>{{ t('vulnwatch.vulnerability') }}</th>
          <th class="col-machines">
            {{ t('vulnwatch.machine') }}
          </th>
          <th class="col-versions">
            {{ t('vulnwatch.versions') }}
          </th>
          <th class="col-due">
            {{ t('vulnwatch.dueDate') }}
          </th>
        </tr>
      </thead>
      <tbody
        v-for="item in items"
        :key="item.id"
        data-test="item"
      >
        <tr class="vuln-row">
          <td class="cell-priority">
            <VulnPriorityBadge :priority="item.priority" />
          </td>
          <td class="cell-product">
            <button
              type="button"
              class="btn btn-ghost-secondary vuln-expand"
              aria-haspopup="dialog"
              @click="emit('open', item.id)"
            >
              <span class="min-w-0">
                <span class="d-block fw-medium text-body text-break">{{ item.product }}</span>
                <span class="d-block small text-secondary text-break">
                  {{ item.identifiers[0] }}<template v-if="item.identifiers.length > 1"> +{{ item.identifiers.length - 1 }}</template>
                </span>
              </span>
              <IconChevronRight
                :size="16"
                class="flex-shrink-0 ms-auto align-self-center text-secondary"
                aria-hidden="true"
              />
            </button>
            <VulnStatusBadge
              :status="shownStatus(item)"
              class="vuln-status"
            />
            <VulnPulls
              v-if="item.pull_requests?.length"
              :pulls="item.pull_requests"
              class="mt-2"
            />
            <VulnDecisionNotice
              :decision="isOpen(item) ? item.decision : undefined"
              class="mt-2"
            />
          </td>
          <td class="cell-machines text-break">
            <div
              v-for="m in item.machines"
              :key="m.host_id ?? m.name"
              data-test="machine"
            >
              <router-link
                v-if="machineRoute(m)"
                :to="machineRoute(m)!"
                class="text-decoration-none vuln-machine"
              >
                {{ m.name }}
              </router-link>
              <span v-else>{{ m.name }}</span>
            </div>
            <div
              v-if="item.location"
              class="text-secondary"
            >
              {{ item.location }}
            </div>
            <span
              v-if="!item.machines.length && !item.location"
              class="text-secondary"
            >—</span>
          </td>
          <td class="cell-versions text-break">
            <span class="visually-hidden">{{ t('vulnwatch.versions') }} : </span>
            {{ (installedVersion(item) ?? t('vulnwatch.versionPerMachine')) || t('vulnwatch.unknownVersion') }}
            →
            {{ item.fixed_version || t('vulnwatch.unknownVersion') }}
          </td>
          <td class="cell-due">
            <VulnDue
              :due-at="item.due_at"
              :now="now"
            />
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconChevronRight } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import type { Vulnerability } from '../../../types/generated'
import { installedVersion, isOpen, machineRoute, shownStatus } from '../lib/vulnwatch'
import VulnDecisionNotice from './VulnDecisionNotice.vue'
import VulnDue from './VulnDue.vue'
import VulnPriorityBadge from './VulnPriorityBadge.vue'
import VulnPulls from './VulnPulls.vue'
import VulnStatusBadge from './VulnStatusBadge.vue'

defineProps<{ items: Vulnerability[]; filtered: boolean; now: number }>()
const emit = defineEmits<{ open: [id: number]; clear: [] }>()

const { t } = useI18n()
</script>

<style scoped>
.vuln-table {
  table-layout: fixed;
}

.col-priority {
  width: 6rem;
}

.col-machines,
.col-versions {
  width: 20%;
}

.col-due {
  width: 9rem;
}

.vuln-row > td {
  vertical-align: top;
}

.min-w-0 {
  min-width: 0;
}

.vuln-expand {
  /* The default hover hides the muted identifier. */
  --tblr-btn-hover-bg: rgba(var(--tblr-secondary-rgb), 0.12);
  --tblr-btn-hover-color: inherit;
  --tblr-btn-active-bg: rgba(var(--tblr-secondary-rgb), 0.12);
  --tblr-btn-active-color: inherit;

  display: flex;
  align-items: flex-start;
  justify-content: flex-start;
  gap: 0.5rem;
  width: 100%;
  min-height: 2rem;
  padding: 0.25rem 0.5rem;
  margin: -0.25rem -0.5rem;
  text-align: left;
  white-space: normal;
}

.vuln-status {
  margin-top: 0.5rem;
}

.vuln-machine {
  display: inline-flex;
  min-height: 2rem;
  align-items: center;
}

/* Below this width the sidebar leaves no room for five columns: one card per line. */
@media (max-width: 1199.98px) {
  .vuln-table,
  .vuln-table tbody {
    display: block;
  }

  .vuln-table thead {
    display: none;
  }

  .vuln-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas:
      'priority due'
      'product product'
      'machines machines'
      'versions versions';
    gap: 0.5rem;
    padding: 0.75rem 1rem;
  }

  .vuln-table tbody + tbody {
    border-top: 1px solid var(--tblr-border-color);
  }

  /* Beats the outer padding .card-table gives the first and last cells. */
  .vuln-table tr > td.cell-priority,
  .vuln-table tr > td.cell-product,
  .vuln-table tr > td.cell-machines,
  .vuln-table tr > td.cell-versions,
  .vuln-table tr > td.cell-due {
    display: block;
    padding: 0;
    border: 0;
  }

  .cell-priority {
    grid-area: priority;
  }

  .cell-product {
    grid-area: product;
  }

  .cell-machines {
    grid-area: machines;
  }

  .cell-versions {
    grid-area: versions;
  }

  .cell-due {
    grid-area: due;
    text-align: right;
  }
}
</style>
