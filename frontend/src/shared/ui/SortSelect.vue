<!-- Sorting for a table whose header is hidden (phone). Works on the same
     useTableSort refs as SortableHeader. -->
<template>
  <FloatingMenu
    class="btn btn-ghost-secondary flex-shrink-0"
    :class="iconOnly ? 'btn-icon' : 'btn-sm'"
    :aria-label="current ? t('common.sortSelect.current', { column: current.label }) : t('common.sortSelect.label')"
    data-test="sort-menu"
  >
    <template #trigger>
      <IconSortDescending
        v-if="direction === 'desc'"
        :size="20"
        class="icon"
      />
      <IconSortAscending
        v-else
        :size="20"
        class="icon"
      />
      {{ iconOnly ? '' : current?.label ?? t('common.sortSelect.label') }}
    </template>
    <span class="dropdown-header">{{ t('common.sortSelect.label') }}</span>
    <button
      v-for="option in options"
      :key="option.key"
      type="button"
      role="menuitemradio"
      class="dropdown-item"
      :class="{ active: option.key === sortKey }"
      :aria-checked="option.key === sortKey"
      @click="sortKey = option.key"
    >
      {{ option.label }}
    </button>
    <template v-if="sortKey !== null">
      <div class="dropdown-divider" />
      <button
        v-for="way in (['asc', 'desc'] as const)"
        :key="way"
        type="button"
        role="menuitemradio"
        class="dropdown-item"
        :class="{ active: way === direction }"
        :aria-checked="way === direction"
        @click="direction = way"
      >
        {{ t(way === 'asc' ? 'common.sortSelect.ascending' : 'common.sortSelect.descending') }}
      </button>
    </template>
  </FloatingMenu>
</template>

<script setup lang="ts" generic="K extends string">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconSortAscending, IconSortDescending } from '@tabler/icons-vue'
import FloatingMenu from './FloatingMenu.vue'

const props = defineProps<{
  options: readonly { key: K; label: string }[]
  /** Next to a search field: the icon alone. */
  iconOnly?: boolean
}>()
const sortKey = defineModel<K | null>('sortKey', { required: true })
const direction = defineModel<'asc' | 'desc'>('direction', { required: true })

const { t } = useI18n()
const current = computed(() => props.options.find((option) => option.key === sortKey.value))
</script>
