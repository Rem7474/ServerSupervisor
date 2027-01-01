<template>
  <div class="card">
    <div class="card-header">
      <div>
        <h3 class="card-title mb-1">
          {{ t('alerts.templatesTitle') }}
        </h3>
        <div class="text-muted small">
          {{ t('alerts.templatesSubtitle') }}
        </div>
      </div>
    </div>

    <LoadingSkeleton
      v-if="loading && !fetched"
      variant="table"
      :lines="3"
      class="m-3"
    />
    <div
      v-else-if="templates.length === 0"
      class="card-body"
    >
      <EmptyState
        :title="t('alerts.noTemplatesTitle')"
        :subtitle="t('alerts.noTemplatesSubtitle')"
      />
    </div>
    <div
      v-else
      class="table-responsive"
    >
      <PhoneListHeader :label="t('alerts.templateCount', { count: templates.length }, templates.length)">
        <SortSelect
          v-model:sort-key="sortKey"
          v-model:direction="sortDir"
          :options="sortOptions"
          class="btn-sm"
        />
      </PhoneListHeader>
      <table class="table table-vcenter table-striped card-table table-mobile-md">
        <thead>
          <tr>
            <th>
              <SortableHeader
                :label="t('alerts.nameColumn')"
                :active="sortKey === 'name'"
                :direction="sortDir"
                @toggle="toggleSort('name')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('alerts.metricColumn')"
                :active="sortKey === 'metric'"
                :direction="sortDir"
                @toggle="toggleSort('metric')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('alerts.thresholdsColumn')"
                :active="sortKey === 'threshold_warn'"
                :direction="sortDir"
                @toggle="toggleSort('threshold_warn')"
              />
            </th>
            <th class="text-end">
              {{ t('alerts.actionsColumn') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="tpl in sortedTemplates"
            :key="tpl.id"
            class="flex-row"
          >
            <td class="fw-semibold text-break flex-fill overflow-hidden">
              {{ tpl.name }}
              <div class="d-md-none fw-normal">
                <code class="small">{{ tpl.metric }} {{ tpl.operator }}</code>
              </div>
              <div class="d-md-none fw-normal small text-secondary">
                {{ t('alerts.thresholdsSummary', { warn: tpl.threshold_warn, crit: tpl.threshold_crit }) }}
              </div>
            </td>
            <td class="d-none d-md-table-cell">
              <code class="small">{{ tpl.metric }} {{ tpl.operator }}</code>
            </td>
            <td class="text-muted small d-none d-md-table-cell">
              {{ t('alerts.thresholdsSummary', { warn: tpl.threshold_warn, crit: tpl.threshold_crit }) }}
            </td>
            <td :class="{ 'd-none d-md-table-cell': !isAdmin }">
              <RowActions
                v-if="isAdmin"
                class="gap-md-2"
                :actions="templateActions(tpl)"
                :name="tpl.name"
              />
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPencil, IconTargetArrow, IconTrash } from '@tabler/icons-vue'
import EmptyState from '../EmptyState.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import SortableHeader from '../common/SortableHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { useTableSort } from '../../composables/useTableSort'
import type { AlertRuleTemplate } from '../../types/generated'

const { t } = useI18n()

const props = withDefaults(defineProps<{
  templates?: AlertRuleTemplate[]
  loading?: boolean
  fetched?: boolean
  isAdmin?: boolean
}>(), {
  templates: () => [],
  loading: false,
  fetched: false,
  isAdmin: false,
})

const { sortKey, sortDir, toggleSort, sortedItems: sortedTemplates } = useTableSort(
  () => props.templates,
  'name',
  {
    name: (tpl) => tpl.name,
    metric: (tpl) => tpl.metric,
    threshold_warn: (tpl) => tpl.threshold_warn ?? 0,
  },
)

const sortOptions = computed(() => [
  { key: 'name', label: t('alerts.nameColumn') },
  { key: 'metric', label: t('alerts.metricColumn') },
  { key: 'threshold_warn', label: t('alerts.thresholdsColumn') },
])

const emit = defineEmits<{
  (e: 'edit', template: AlertRuleTemplate): void
  (e: 'delete', template: AlertRuleTemplate): void
  (e: 'apply', template: AlertRuleTemplate): void
}>()

function templateActions(tpl: AlertRuleTemplate): RowAction[] {
  return [
    { key: 'apply', label: t('alerts.applyToHostsTooltip'), text: t('alerts.applyButton'), icon: IconTargetArrow, run: () => emit('apply', tpl) },
    { key: 'edit', label: t('alerts.editTooltip'), ariaLabel: t('alerts.editTemplateAriaLabel'), icon: IconPencil, run: () => emit('edit', tpl) },
    { key: 'delete', label: t('alerts.deleteTooltip'), ariaLabel: t('alerts.deleteTemplateAriaLabel'), icon: IconTrash, tone: 'danger', run: () => emit('delete', tpl) },
  ]
}
</script>
