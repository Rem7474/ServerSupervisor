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
      <SortSelect
        v-model:sort-key="sortKey"
        v-model:direction="sortDir"
        :options="sortOptions"
        class="d-md-none m-2"
      />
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
            class="flex-row flex-wrap"
          >
            <td class="fw-semibold text-break col-12 col-md-auto">
              {{ tpl.name }}
            </td>
            <td class="flex-fill">
              <code class="small">{{ tpl.metric }} {{ tpl.operator }}</code>
            </td>
            <td class="text-muted small flex-fill">
              {{ t('alerts.thresholdsSummary', { warn: tpl.threshold_warn, crit: tpl.threshold_crit }) }}
            </td>
            <td
              class="text-md-end col-12 col-md-auto"
              :class="isAdmin ? '' : 'd-none d-md-table-cell'"
            >
              <div class="btn-list justify-content-md-end flex-wrap flex-md-nowrap">
                <button
                  v-if="isAdmin"
                  type="button"
                  class="btn btn-sm btn-ghost-secondary d-inline-flex align-items-center justify-content-center gap-1"
                  :title="t('alerts.applyToHostsTooltip')"
                  @click="$emit('apply', tpl)"
                >
                  <IconTargetArrow :size="14" />
                  {{ t('alerts.applyButton') }}
                </button>
                <button
                  v-if="isAdmin"
                  type="button"
                  class="btn btn-sm btn-ghost-secondary d-inline-flex align-items-center justify-content-center gap-1"
                  :title="t('alerts.editTooltip')"
                  :aria-label="t('alerts.editTemplateAriaLabel')"
                  @click="$emit('edit', tpl)"
                >
                  <IconPencil :size="14" />
                  <span class="d-md-none">{{ t('alerts.editTooltip') }}</span>
                </button>
                <button
                  v-if="isAdmin"
                  type="button"
                  class="btn btn-sm btn-ghost-danger d-inline-flex align-items-center justify-content-center gap-1"
                  :title="t('alerts.deleteTooltip')"
                  :aria-label="t('alerts.deleteTemplateAriaLabel')"
                  @click="$emit('delete', tpl)"
                >
                  <IconTrash :size="14" />
                  <span class="d-md-none">{{ t('alerts.deleteTooltip') }}</span>
                </button>
              </div>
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

defineEmits<{
  (e: 'edit', template: AlertRuleTemplate): void
  (e: 'delete', template: AlertRuleTemplate): void
  (e: 'apply', template: AlertRuleTemplate): void
}>()
</script>
