<template>
  <div class="card mb-4">
    <div class="card-body d-flex flex-wrap gap-2 align-items-end traffic-filters">
      <div class="d-flex d-md-none gap-2 w-100">
        <button
          type="button"
          class="btn"
          :aria-expanded="shown"
          data-test="filters-toggle"
          @click="shown = !shown"
        >
          <IconFilter
            :size="16"
            class="icon"
            aria-hidden="true"
          />
          {{ t('security.filtersButton') }}
          <span
            v-if="activeFilters"
            class="badge bg-primary-lt text-primary ms-2"
          >{{ activeFilters }}</span>
        </button>
        <button
          type="button"
          class="btn btn-icon ms-auto"
          :disabled="loading"
          :title="t('security.refreshButton')"
          :aria-label="t('security.refreshButton')"
          data-test="refresh-icon"
          @click="$emit('refresh')"
        >
          <span
            v-if="loading"
            class="spinner-border spinner-border-sm"
          />
          <IconRefresh
            v-else
            :size="16"
            aria-hidden="true"
          />
        </button>
      </div>

      <div
        class="traffic-filter-field"
        :class="{ 'd-none d-md-block': !shown }"
      >
        <label
          :for="`${uid}-1`"
          class="form-label mb-1"
        >{{ t('security.sourceLabel') }}</label>
        <div class="input-group input-group-sm">
          <select
            :id="`${uid}-1`"
            v-model="source"
            class="form-select form-select-sm"
            :disabled="loading"
            style="min-width: 9rem;"
          >
            <option value="">
              {{ t('security.allSourcesOption') }}
            </option>
            <option value="npm">
              npm
            </option>
            <option value="nginx">
              nginx
            </option>
            <option value="apache">
              apache
            </option>
            <option value="caddy">
              caddy
            </option>
          </select>
          <span
            v-if="loading"
            class="input-group-text px-2"
          >
            <span
              class="spinner-border"
              style="width:.75rem;height:.75rem;border-width:2px"
            />
          </span>
          <span
            v-else-if="sourceHasNoData"
            class="input-group-text px-2 text-warning"
            :title="t('security.noDataForSourceTooltip')"
          >
            <IconAlertTriangle :size="14" />
          </span>
        </div>
      </div>

      <div
        class="traffic-filter-field"
        :class="{ 'd-none d-md-block': !shown }"
      >
        <label
          :for="`${uid}-2`"
          class="form-label mb-1"
        >{{ t('security.hostLabel') }}</label>
        <select
          :id="`${uid}-2`"
          v-model="hostId"
          class="form-select form-select-sm"
          :disabled="loading"
          style="min-width: 12rem;"
        >
          <option value="">
            {{ t('security.allHostsOption') }}
          </option>
          <option
            v-for="h in hostsStore.hosts"
            :key="h.id"
            :value="h.id"
          >
            {{ h.name || h.hostname || h.ip_address }}
          </option>
        </select>
      </div>

      <button
        type="button"
        class="btn btn-primary btn-sm d-none d-md-inline-flex"
        :disabled="loading"
        @click="$emit('refresh')"
      >
        <span
          v-if="loading"
          class="spinner-border spinner-border-sm me-1"
        />
        {{ t('security.refreshButton') }}
      </button>

      <div
        class="traffic-filter-field ms-auto"
        :class="{ 'd-none d-md-block': !shown }"
      >
        <label
          :for="`${uid}-3`"
          class="form-label mb-1"
        >{{ t('security.searchDomainOrIpLabel') }}</label>
        <div class="input-group input-group-sm">
          <input
            :id="`${uid}-3`"
            v-model="searchTerm"
            type="text"
            class="form-control form-control-sm"
            :placeholder="t('security.searchPlaceholderExample')"
            style="min-width: 16rem;"
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
            inputmode="url"
            enterkeyhint="search"
            @keyup.enter="$emit('search')"
          >
          <button
            type="button"
            class="btn btn-sm"
            data-test="view-requests"
            :disabled="!searchTerm.trim()"
            @click="$emit('search')"
          >
            {{ t('security.viewRequestsButton') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconAlertTriangle, IconFilter, IconRefresh } from '@tabler/icons-vue'
import { useHostsStore } from '../../stores/hosts'

const uid = useId()

const { t } = useI18n()

withDefaults(defineProps<{
  loading?: boolean
  sourceHasNoData?: boolean
}>(), {
  loading: false,
  sourceHasNoData: false,
})

defineEmits<{
  refresh: []
  search: []
}>()

const source = defineModel<string>('source', { required: true })
const hostId = defineModel<string>('hostId', { required: true })
const searchTerm = defineModel<string>('searchTerm', { required: true })

const hostsStore = useHostsStore()

/** Phones only: the filters fold behind their button. */
const shown = ref(false)
const activeFilters = computed(() => [source.value, hostId.value, searchTerm.value.trim()].filter(Boolean).length)
</script>

<style scoped>
@media (max-width: 992px) {
  .traffic-filters {
    align-items: stretch !important;
  }

  .traffic-filter-field {
    flex: 1 1 220px;
  }

  .traffic-filter-field .form-select,
  .traffic-filter-field .form-control {
    min-width: 0 !important;
    width: 100%;
  }
}
</style>
