<template>
  <DataToolbar
    searchable
    :search="search"
    :search-placeholder="t('apt.searchHostPlaceholder')"
    @update:search="search = $event"
  >
    <template #right>
      <div class="btn-group apt-filters">
        <button
          v-for="f in filterOptions"
          :key="f.value"
          type="button"
          class="btn btn-sm"
          :class="quickFilter === f.value ? 'btn-primary' : ''"
          @click="quickFilter = f.value"
        >
          {{ f.label }}
        </button>
      </div>
      <select
        v-model="sortKey"
        class="form-select form-select-sm sort-select"
      >
        <option value="name">
          {{ t('apt.sortByName') }}
        </option>
        <option value="pending">
          {{ t('apt.sortByPending') }}
        </option>
        <option value="security">
          {{ t('apt.sortBySecurity') }}
        </option>
        <option value="cve">
          {{ t('apt.sortByCve') }}
        </option>
      </select>
      <button
        type="button"
        class="btn btn-sm"
        :title="sortDir === 'asc' ? t('apt.sortAscTitle') : t('apt.sortDescTitle')"
        @click="sortDir = sortDir === 'asc' ? 'desc' : 'asc'"
      >
        <IconSortAscending
          v-if="sortDir === 'asc'"
          :size="16"
        />
        <IconSortDescending
          v-else
          :size="16"
        />
      </button>
    </template>
    <template #bottom>
      <div class="d-flex flex-wrap align-items-center gap-3">
        <label class="form-check">
          <input
            v-model="allSelected"
            type="checkbox"
            class="form-check-input"
          >
          <span class="form-check-label">{{ selectAllLabel }}</span>
        </label>
        <div class="ms-auto d-flex flex-wrap gap-2">
          <component
            :is="compact ? BulkActionBar : 'div'"
            v-bind="compact ? { count: selectedCount } : { class: 'd-contents' }"
            @clear="$emit('clear-selection')"
          >
            <template v-if="canRunApt && selectedCount > 0">
              <button
                type="button"
                class="btn btn-sm"
                :disabled="!!bulkLoading"
                @click="$emit('bulk-cmd', 'update')"
              >
                <span
                  v-if="bulkLoading === 'update'"
                  class="spinner-border spinner-border-sm me-1"
                  role="status"
                />
                {{ t('apt.aptUpdateWithCount', { count: selectedCount }) }}
              </button>
              <button
                type="button"
                class="btn btn-outline-primary btn-sm"
                :disabled="!!bulkLoading"
                @click="$emit('bulk-cmd', 'upgrade')"
              >
                <span
                  v-if="bulkLoading === 'upgrade'"
                  class="spinner-border spinner-border-sm me-1"
                  role="status"
                />
                {{ t('apt.aptUpgradeWithCount', { count: selectedCount }) }}
              </button>
              <button
                type="button"
                class="btn btn-outline-danger btn-sm"
                :disabled="!!bulkLoading"
                @click="$emit('bulk-cmd', 'dist-upgrade')"
              >
                <span
                  v-if="bulkLoading === 'dist-upgrade'"
                  class="spinner-border spinner-border-sm me-1"
                  role="status"
                />
                {{ t('apt.aptDistUpgradeWithCount', { count: selectedCount }) }}
              </button>
            </template>
            <button
              v-if="canRunApt && outdatedCount > 0"
              type="button"
              class="btn btn-outline-primary btn-sm"
              :disabled="agentUpdateLoading"
              @click="$emit('agent-update-cmd')"
            >
              <span
                v-if="agentUpdateLoading"
                class="spinner-border spinner-border-sm me-1"
                role="status"
              />
              {{ t('apt.updateAgentsWithCount', { count: outdatedCount }) }}
            </button>
          </component>
          <span
            v-if="selectedCount === 0"
            class="text-secondary small align-self-center"
          >{{ t('apt.selectHostsForBulkActions') }}</span>
        </div>
      </div>
    </template>
  </DataToolbar>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DataToolbar from '../common/DataToolbar.vue'
import BulkActionBar from '../BulkActionBar.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'
import { IconSortAscending, IconSortDescending } from '@tabler/icons-vue'

const { t } = useI18n()

const props = defineProps<{
  filterOptions: { value: string, label: string }[]
  canRunApt: boolean
  selectedCount: number
  bulkLoading: string | null
  filteredCount: number
  outdatedCount: number
  agentUpdateLoading: boolean
}>()

defineEmits<{
  (e: 'bulk-cmd', command: string): void
  (e: 'agent-update-cmd'): void
  (e: 'clear-selection'): void
}>()

// Under 992 px the selection is made far below the toolbar.
const compact = useMediaQuery('(max-width: 991.98px)')

const search = defineModel<string>('search', { required: true })
const quickFilter = defineModel<string>('quickFilter', { required: true })
const sortKey = defineModel<'name' | 'pending' | 'security' | 'cve'>('sortKey', { required: true })
const sortDir = defineModel<'asc' | 'desc'>('sortDir', { required: true })
const allSelected = defineModel<boolean>('allSelected', { required: true })

// "Select all hosts" is misleading once a search/filter reduces the visible
// list — the checkbox only ever selects the filtered subset (see useApt.ts's
// selectAll), so say so explicitly rather than implying a fleet-wide
// selection right before a bulk action like dist-upgrade.
const isFiltered = computed(() => !!search.value.trim() || quickFilter.value !== 'all')
const selectAllLabel = computed(() =>
  isFiltered.value
    ? t('apt.selectFilteredHosts', { count: props.filteredCount }, props.filteredCount)
    : t('apt.selectAllHosts')
)
</script>

<style scoped>
.sort-select { width: auto; }

/* Five joined buttons are wider than a phone; let them wrap as separate
   pills instead of clipping the last one. */
@media (max-width: 575px) {
  .apt-filters {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
  }

  .apt-filters > .btn {
    flex: 0 0 auto;
    border-radius: var(--tblr-btn-border-radius, var(--tblr-border-radius));
  }
}
</style>
