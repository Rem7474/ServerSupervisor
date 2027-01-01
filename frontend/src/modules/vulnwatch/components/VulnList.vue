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
        v-for="item in items"
        :key="item.id"
        data-test="item"
      >
        <tr class="flex-row flex-wrap">
          <td class="align-top order-first col-6 col-xl-auto">
            <VulnPriorityBadge :priority="item.priority" />
          </td>
          <td class="align-top col-12 col-xl-auto">
            <button
              type="button"
              class="list-group-item list-group-item-action border-0 rounded d-flex align-items-start gap-2 px-2 py-1"
              aria-haspopup="dialog"
              @click="emit('open', item.id)"
            >
              <span class="min-w-0 flex-fill">
                <span class="d-block fw-medium text-body text-break">{{ item.product }}</span>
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
          <td class="align-top text-break col-12 col-xl-auto">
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
            class="align-top text-break col-12 col-xl-auto"
            data-test="cell-versions"
          >
            <span class="visually-hidden">{{ t('vulnwatch.versions') }} : </span>
            {{ (installedVersion(item) ?? t('vulnwatch.versionPerMachine')) || t('vulnwatch.unknownVersion') }}
            →
            {{ item.fixed_version || t('vulnwatch.unknownVersion') }}
          </td>
          <td
            class="align-top order-first col-6 col-xl-auto text-end text-xl-start text-nowrap"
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

