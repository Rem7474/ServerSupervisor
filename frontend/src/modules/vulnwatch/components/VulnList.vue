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
      class="table card-table table-mobile-xl"
    >
      <thead>
        <tr>
          <th>
            {{ t('vulnwatch.priority') }}
          </th>
          <th>{{ t('vulnwatch.vulnerability') }}</th>
          <th>
            {{ t('vulnwatch.machine') }}
          </th>
          <th>
            {{ t('vulnwatch.versions') }}
          </th>
          <th>
            {{ t('vulnwatch.dueDate') }}
          </th>
        </tr>
      </thead>
      <tbody
        v-for="item in pagedLines"
        :key="item.id"
        data-test="item"
      >
        <tr class="flex-row">
          <td class="align-top d-none d-xl-table-cell">
            <VulnPriorityBadge :priority="item.priority" />
          </td>
          <td class="align-top flex-fill overflow-hidden">
            <button
              type="button"
              class="list-group-item list-group-item-action border-0 rounded d-flex align-items-start gap-2 px-0 px-xl-2 py-1"
              aria-haspopup="dialog"
              @click="emit('open', item.id)"
            >
              <span class="min-w-0 flex-fill">
                <span class="d-flex align-items-start gap-2">
                  <VulnPriorityBadge
                    :priority="item.priority"
                    class="d-xl-none flex-shrink-0"
                  />
                  <span class="flex-fill fw-medium text-body text-break">{{ item.product }}</span>
                  <VulnDue
                    :due-at="item.due_at"
                    :now="now"
                    class="d-xl-none flex-shrink-0 small"
                  />
                </span>
                <span class="d-block small text-secondary text-break">
                  {{ item.identifiers[0] }}<template v-if="item.identifiers.length > 1"> +{{ item.identifiers.length - 1 }}</template>
                </span>
              </span>
              <IconChevronRight
                :size="16"
                class="flex-shrink-0 align-self-center text-secondary"
                aria-hidden="true"
              />
            </button>
            <!-- The cells of a wide screen, in one line. -->
            <div class="d-xl-none small text-secondary text-break">
              <span class="visually-hidden">{{ t('vulnwatch.versions') }} : </span>{{ versions(item) }}
              <template
                v-for="m in item.machines"
                :key="m.host_id ?? m.name"
              >
                ·
                <router-link
                  v-if="machineRoute(m)"
                  :to="machineRoute(m)!"
                  class="text-decoration-none d-inline-block py-1"
                >
                  {{ m.name }}
                </router-link>
                <template v-else>
                  {{ m.name }}
                </template>
              </template>
              <template v-if="item.location">
                · {{ item.location }}
              </template>
            </div>
            <VulnStatusBadge
              :status="shownStatus(item)"
              class="mt-2"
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
          <td class="align-top text-break d-none d-xl-table-cell">
            <div
              v-for="m in item.machines"
              :key="m.host_id ?? m.name"
              data-test="machine"
            >
              <router-link
                v-if="machineRoute(m)"
                :to="machineRoute(m)!"
                class="text-decoration-none d-inline-block py-1"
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
          <td
            class="align-top text-break d-none d-xl-table-cell"
            data-test="cell-versions"
          >
            <span class="visually-hidden">{{ t('vulnwatch.versions') }} : </span>
            {{ versions(item) }}
          </td>
          <td
            class="align-top d-none d-xl-table-cell text-nowrap"
            data-test="cell-due"
          >
            <VulnDue
              :due-at="item.due_at"
              :now="now"
            />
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
import { IconChevronRight } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import ListFooter from '../../../shared/ui/ListFooter.vue'
import { usePagination } from '../../../composables/usePagination'
import type { Vulnerability } from '../../../types/generated'
import { installedVersion, isOpen, machineRoute, shownStatus } from '../lib/vulnwatch'
import VulnDecisionNotice from './VulnDecisionNotice.vue'
import VulnDue from './VulnDue.vue'
import VulnPriorityBadge from './VulnPriorityBadge.vue'
import VulnPulls from './VulnPulls.vue'
import VulnStatusBadge from './VulnStatusBadge.vue'

const props = defineProps<{
  items: Vulnerability[]
  filtered: boolean
  now: number
  /** Changes with the filters: the list goes back to its start. */
  resetKey?: string
}>()
const emit = defineEmits<{ open: [id: number]; clear: [] }>()

const { t } = useI18n()
const { pagedItems: pagedLines, footer, setPage, nextPage } = usePagination({
  items: computed(() => props.items),
  pageSize: 25,
  allFromTablet: true,
  resetOn: [() => props.resetKey],
})

function versions(item: Vulnerability): string {
  const unknown = t('vulnwatch.unknownVersion')
  return `${(installedVersion(item) ?? t('vulnwatch.versionPerMachine')) || unknown} → ${item.fixed_version || unknown}`
}
</script>

