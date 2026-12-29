<!-- Sorting for a table whose header is hidden (cards on a phone). Works on the
     same useTableSort refs as SortableHeader. -->
<template>
  <div class="d-flex gap-2 sort-select">
    <select
      class="form-select"
      :aria-label="t('common.sortSelect.label')"
      :value="sortKey ?? ''"
      @change="onKeyChange"
    >
      <option
        v-if="sortKey === null"
        value=""
        disabled
      >
        {{ t('common.sortSelect.label') }}
      </option>
      <option
        v-for="option in options"
        :key="option.key"
        :value="option.key"
      >
        {{ option.label }}
      </option>
    </select>
    <button
      type="button"
      class="btn btn-icon"
      :disabled="sortKey === null"
      :aria-label="directionLabel"
      :title="directionLabel"
      @click="direction = direction === 'asc' ? 'desc' : 'asc'"
    >
      <IconSortDescending
        v-if="direction === 'desc'"
        :size="16"
        class="icon"
      />
      <IconSortAscending
        v-else
        :size="16"
        class="icon"
      />
    </button>
  </div>
</template>

<script setup lang="ts" generic="K extends string">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconSortAscending, IconSortDescending } from '@tabler/icons-vue'

defineProps<{ options: readonly { key: K; label: string }[] }>()
const sortKey = defineModel<K | null>('sortKey', { required: true })
const direction = defineModel<'asc' | 'desc'>('direction', { required: true })

const { t } = useI18n()
const directionLabel = computed(() =>
  t(direction.value === 'asc' ? 'common.sortSelect.ascending' : 'common.sortSelect.descending'),
)

function onKeyChange(event: Event): void {
  sortKey.value = (event.target as HTMLSelectElement).value as K
}
</script>

<style scoped>
.sort-select .form-select,
.sort-select .btn {
  min-height: 44px;
}

.sort-select .btn {
  min-width: 44px;
  flex: none;
}
</style>
