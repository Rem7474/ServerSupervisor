<template>
  <div class="card mb-3">
    <div class="card-body py-2">
      <div class="d-flex flex-column flex-lg-row gap-2 align-items-stretch align-items-lg-center justify-content-between">
        <div
          class="d-flex flex-wrap gap-2 align-items-center col-12 col-lg"
          data-test="toolbar-left"
        >
          <slot name="left">
            <div
              v-if="searchable"
              class="d-flex gap-2 col-12 col-lg-3"
            >
              <input
                :value="search"
                type="text"
                class="form-control form-control-sm"
                :placeholder="searchPlaceholder"
                autocapitalize="none"
                autocorrect="off"
                spellcheck="false"
                enterkeyhint="search"
                @input="emit('update:search', ($event.target as HTMLInputElement).value)"
              >
              <button
                v-if="foldable"
                type="button"
                class="btn btn-sm btn-icon position-relative flex-shrink-0 d-md-none"
                :class="{ active: open }"
                :aria-label="t('common.filters')"
                :aria-expanded="open"
                data-test="toolbar-toggle"
                @click="open = !open"
              >
                <IconFilter
                  :size="20"
                  class="icon"
                />
                <span
                  v-if="activeFilters"
                  class="badge badge-sm badge-notification bg-blue text-blue-fg"
                >{{ activeFilters }}</span>
              </button>
              <slot name="phone" />
            </div>
          </slot>
          <div
            v-if="$slots.filters"
            class="flex-wrap gap-2 align-items-center col-12 col-lg-auto"
            :class="foldClass"
            data-test="toolbar-filters"
          >
            <slot name="filters" />
          </div>
        </div>
        <div
          v-if="$slots.right"
          class="flex-wrap gap-2 align-items-center justify-content-lg-end col-12 col-lg-auto"
          :class="foldClass"
          data-test="toolbar-right"
        >
          <slot name="right" />
        </div>
      </div>
      <div
        v-if="$slots.bottom"
        class="mt-2"
      >
        <slot name="bottom" />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconFilter } from '@tabler/icons-vue'

const props = withDefaults(defineProps<{
  searchable?: boolean
  search?: string
  searchPlaceholder?: string
  /** Number of filters in use. When given, a phone folds the filters behind a button that shows it. */
  activeFilters?: number
}>(), {
  searchable: false,
  search: '',
  searchPlaceholder: 'Rechercher...',
  activeFilters: undefined,
})

const emit = defineEmits<{
  (e: 'update:search', value: string): void
}>()

const { t } = useI18n()
const open = ref(false)
const foldable = computed(() => props.activeFilters !== undefined)
const foldClass = computed(() => (foldable.value && !open.value ? 'd-none d-md-flex' : 'd-flex'))
</script>
