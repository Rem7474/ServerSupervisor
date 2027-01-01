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
              class="col-12 col-lg-3"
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
            </div>
          </slot>
          <div
            v-if="$slots.filters"
            class="d-flex flex-wrap gap-2 align-items-center col-12 col-lg-auto"
            data-test="toolbar-filters"
          >
            <slot name="filters" />
          </div>
        </div>
        <div
          v-if="$slots.right"
          class="d-flex flex-wrap gap-2 align-items-center justify-content-lg-end col-12 col-lg-auto"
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
withDefaults(defineProps<{
  searchable?: boolean
  search?: string
  searchPlaceholder?: string
}>(), {
  searchable: false,
  search: '',
  searchPlaceholder: 'Rechercher...',
})

const emit = defineEmits<{
  (e: 'update:search', value: string): void
}>()
</script>
