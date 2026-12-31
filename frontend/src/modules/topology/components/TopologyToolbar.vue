<template>
  <div class="d-flex flex-wrap align-items-center gap-2 mb-3">
    <div class="input-icon topology-search">
      <span class="input-icon-addon"><IconSearch :size="16" /></span>
      <input
        v-model="search"
        type="search"
        class="form-control"
        :placeholder="t(phone ? 'topology.searchShortPlaceholder' : 'topology.searchPlaceholder')"
        :aria-label="t('topology.searchPlaceholder')"
        autocapitalize="none"
        autocorrect="off"
        spellcheck="false"
        enterkeyhint="search"
      >
    </div>
    <select
      v-if="!searchOnly"
      v-model="filter"
      class="form-select w-auto"
      :aria-label="t('topology.filterLabel')"
    >
      <option value="">
        {{ t('topology.filterAll') }}
      </option>
      <option
        v-for="key in MACHINE_FILTERS"
        :key="key"
        :value="key"
      >
        {{ t(`topology.filter.${key}`) }}
      </option>
    </select>
    <span
      class="text-secondary small"
      role="status"
    ><slot /></span>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconSearch } from '@tabler/icons-vue'
import { useMediaQuery } from '../../../composables/useMediaQuery'
import { MACHINE_FILTERS, type MachineFilter } from '../lib/topology'

defineProps<{ searchOnly?: boolean }>()
const search = defineModel<string>('search', { required: true })
const filter = defineModel<MachineFilter>('filter', { default: '' })
const { t } = useI18n()
const phone = useMediaQuery('(max-width: 575.98px)')
</script>

<style scoped>
.topology-search {
  flex: 0 1 22rem;
  min-width: 12rem;
}
</style>
