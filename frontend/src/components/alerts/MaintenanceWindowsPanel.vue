<template>
  <div class="card">
    <div class="card-header d-flex flex-column flex-lg-row align-items-start align-items-lg-center justify-content-between gap-3">
      <div>
        <h3 class="card-title mb-1">
          {{ t('alerts.maintenanceTitle') }}
        </h3>
        <div class="text-muted small">
          {{ t('alerts.maintenanceSubtitle') }}
        </div>
      </div>
      <button
        v-if="isAdmin"
        type="button"
        class="btn btn-primary btn-sm"
        @click="toggleForm"
      >
        <IconPlus
          :size="14"
          class="icon me-1"
        />
        {{ t('alerts.newWindowButton') }}
      </button>
    </div>

    <div
      v-if="showForm"
      class="card-body border-bottom"
    >
      <form @submit.prevent="onSubmit">
        <div class="row g-3">
          <div class="col-12 col-lg-4">
            <label
              :for="`${uid}-1`"
              class="form-label"
            >{{ t('alerts.hostLabel') }}</label>
            <select
              :id="`${uid}-1`"
              v-model="form.hostId"
              class="form-select"
              required
            >
              <option
                value=""
                disabled
              >
                {{ t('alerts.chooseScopeOption') }}
              </option>
              <option :value="ALL_HOSTS">
                {{ t('alerts.allHostsAdminOption') }}
              </option>
              <option
                v-for="h in hosts"
                :key="h.id"
                :value="h.id"
              >
                {{ h.name }}
              </option>
            </select>
            <div class="form-hint">
              {{ t('alerts.allHostsHint') }}
            </div>
          </div>
          <div class="col-12 col-lg-4">
            <label
              :for="`${uid}-2`"
              class="form-label required"
            >{{ t('alerts.startsAtLabel') }}</label>
            <input
              :id="`${uid}-2`"
              v-model="form.startsAt"
              type="datetime-local"
              class="form-control"
              required
            >
          </div>
          <div class="col-12 col-lg-4">
            <label
              :for="`${uid}-3`"
              class="form-label required"
            >{{ t('alerts.endsAtLabel') }}</label>
            <input
              :id="`${uid}-3`"
              v-model="form.endsAt"
              type="datetime-local"
              class="form-control"
              required
            >
            <div class="d-flex gap-2 mt-2">
              <button
                v-for="hours in QUICK_DURATIONS"
                :key="hours"
                type="button"
                class="btn btn-sm flex-fill"
                :disabled="!form.startsAt"
                @click="setDuration(hours)"
              >
                {{ t('alerts.durationHours', { hours }) }}
              </button>
            </div>
          </div>
          <div class="col-12">
            <label
              :for="`${uid}-4`"
              class="form-label required"
            >{{ t('alerts.reasonLabel') }}</label>
            <input
              :id="`${uid}-4`"
              v-model="form.reason"
              type="text"
              class="form-control"
              :placeholder="t('alerts.reasonPlaceholder')"
              required
            >
          </div>
        </div>

        <div
          v-if="saveError"
          class="alert alert-danger mt-3 mb-0"
        >
          {{ saveError }}
        </div>

        <div class="d-flex gap-2 mt-3">
          <button
            type="submit"
            class="btn btn-primary"
            :disabled="saving"
          >
            <span
              v-if="saving"
              class="spinner-border spinner-border-sm me-2"
            />
            {{ t('alerts.createButton') }}
          </button>
          <button
            type="button"
            class="btn"
            @click="showForm = false"
          >
            {{ t('alerts.cancelButton') }}
          </button>
        </div>
      </form>
    </div>

    <div
      v-if="error"
      class="alert alert-danger m-3 mb-0"
    >
      {{ error }}
    </div>

    <LoadingSkeleton
      v-if="loading && !fetched"
      variant="table"
      :lines="3"
      class="m-3"
    />

    <div
      v-else
      class="table-responsive"
    >
      <PhoneListHeader
        v-if="windows.length"
        :label="t('alerts.windowCount', { count: windows.length }, windows.length)"
      >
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
                :label="t('alerts.scopeColumn')"
                :active="sortKey === 'scope'"
                :direction="sortDir"
                @toggle="toggleSort('scope')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('alerts.reasonLabel')"
                :active="sortKey === 'reason'"
                :direction="sortDir"
                @toggle="toggleSort('reason')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('alerts.startsAtLabel')"
                :active="sortKey === 'starts_at'"
                :direction="sortDir"
                @toggle="toggleSort('starts_at')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('alerts.endsAtLabel')"
                :active="sortKey === 'ends_at'"
                :direction="sortDir"
                @toggle="toggleSort('ends_at')"
              />
            </th>
            <th>
              <SortableHeader
                :label="t('alerts.createdByColumn')"
                :active="sortKey === 'created_by'"
                :direction="sortDir"
                @toggle="toggleSort('created_by')"
              />
            </th>
            <th class="text-end">
              {{ t('alerts.actionsColumn') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="windows.length === 0">
            <td colspan="6">
              <EmptyState
                :title="t('alerts.noWindowsTitle')"
                :subtitle="t('alerts.noWindowsSubtitle')"
              />
            </td>
          </tr>
          <tr
            v-for="w in sortedWindows"
            :key="w.id"
            class="flex-row"
          >
            <td class="text-break flex-fill overflow-hidden">
              <span
                v-if="!w.host_id"
                class="badge bg-orange-lt text-orange"
              >{{ t('alerts.allHostsBadge') }}</span>
              <span
                v-else
                class="fw-medium"
              >{{ w.host_name || w.host_id }}</span>
              <div class="d-md-none">
                {{ w.reason }}
              </div>
              <div class="d-md-none small text-secondary">
                {{ t('alerts.startsAtLabel') }} {{ formatLocaleDateTime(w.starts_at) }}
              </div>
              <div class="d-md-none small text-secondary">
                {{ t('alerts.untilLabel') }} {{ formatLocaleDateTime(w.ends_at) }}<template v-if="w.created_by">
                  · {{ t('alerts.createdByColumn') }} {{ w.created_by }}
                </template>
              </div>
            </td>
            <td class="text-break d-none d-md-table-cell">
              {{ w.reason }}
            </td>
            <td
              class="d-none d-md-table-cell"
              :data-label="t('alerts.startsAtLabel')"
            >
              {{ formatLocaleDateTime(w.starts_at) }}
            </td>
            <td class="d-none d-md-table-cell">
              {{ formatLocaleDateTime(w.ends_at) }}
            </td>
            <td class="text-muted d-none d-md-table-cell">
              {{ w.created_by }}
            </td>
            <td>
              <RowActions
                :actions="windowActions(w)"
                :name="w.host_name || w.host_id || t('alerts.allHostsBadge')"
              />
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPlus, IconTrash } from '@tabler/icons-vue'
import EmptyState from '../EmptyState.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import SortableHeader from '../common/SortableHeader.vue'
import SortSelect from '../../shared/ui/SortSelect.vue'
import PhoneListHeader from '../../shared/ui/PhoneListHeader.vue'
import RowActions, { type RowAction } from '../../shared/ui/RowActions.vue'
import { useTableSort } from '../../composables/useTableSort'
import { useMaintenanceWindows } from '../../composables/useMaintenanceWindows'
import { useDateFormatter } from '../../composables/useDateFormatter'
import { useHostsStore } from '../../stores/hosts'
import { storeToRefs } from 'pinia'

const uid = useId()

defineProps<{ isAdmin: boolean }>()

const { t } = useI18n()
const { formatLocaleDateTime } = useDateFormatter()
const hostsStore = useHostsStore()
const { hosts } = storeToRefs(hostsStore)

const { windows, loading, fetched, error, saving, saveError, load, create, remove } = useMaintenanceWindows()

const { sortKey, sortDir, toggleSort, sortedItems: sortedWindows } = useTableSort(
  () => windows.value,
  'starts_at',
  {
    scope: (w) => (w.host_id ? (w.host_name || w.host_id) : ''),
    reason: (w) => w.reason,
    starts_at: (w) => w.starts_at,
    ends_at: (w) => w.ends_at,
    created_by: (w) => w.created_by ?? '',
  },
  'desc',
)

const sortOptions = computed(() => [
  { key: 'scope', label: t('alerts.scopeColumn') },
  { key: 'reason', label: t('alerts.reasonLabel') },
  { key: 'starts_at', label: t('alerts.startsAtLabel') },
  { key: 'ends_at', label: t('alerts.endsAtLabel') },
  { key: 'created_by', label: t('alerts.createdByColumn') },
])

function windowActions(w: (typeof windows.value)[number]): RowAction[] {
  return [
    { key: 'delete', label: t('alerts.deleteTooltip'), ariaLabel: t('alerts.deleteWindowAriaLabel'), icon: IconTrash, tone: 'danger', run: () => { void remove(w) } },
  ]
}

// Global silence is an explicit choice: the empty value is the unselected state.
const ALL_HOSTS = '*'
const QUICK_DURATIONS = [1, 4, 24]

const showForm = ref(false)
const form = reactive({ hostId: '', reason: '', startsAt: '', endsAt: '' })

/** The value a datetime-local input expects: local time, to the minute. */
function toInputValue(date: Date): string {
  return new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString().slice(0, 16)
}

function toggleForm(): void {
  showForm.value = !showForm.value
  if (showForm.value) form.startsAt = toInputValue(new Date())
}

function setDuration(hours: number): void {
  form.endsAt = toInputValue(new Date(new Date(form.startsAt).getTime() + hours * 3_600_000))
}

async function onSubmit(): Promise<void> {
  const ok = await create(form.hostId === ALL_HOSTS ? null : form.hostId, {
    reason: form.reason,
    starts_at: new Date(form.startsAt).toISOString(),
    ends_at: new Date(form.endsAt).toISOString(),
  })
  if (ok) {
    showForm.value = false
    form.hostId = ''
    form.reason = ''
    form.startsAt = ''
    form.endsAt = ''
  }
}

onMounted(async () => {
  await Promise.all([load(), hostsStore.fetchHosts()])
})
</script>
