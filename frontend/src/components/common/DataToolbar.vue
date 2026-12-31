<template>
  <div class="card mb-3">
    <div class="card-body py-2">
      <div class="d-flex flex-column flex-lg-row gap-2 align-items-stretch align-items-lg-center justify-content-between">
        <div class="ui-toolbar-left d-flex flex-wrap gap-2 align-items-center flex-grow-1">
          <slot name="left">
            <input
              v-if="searchable"
              :value="search"
              type="text"
              class="form-control form-control-sm ui-toolbar-search"
              :placeholder="searchPlaceholder"
              autocapitalize="none"
              autocorrect="off"
              spellcheck="false"
              enterkeyhint="search"
              @input="emit('update:search', ($event.target as HTMLInputElement).value)"
            >
          </slot>
          <div
            v-if="$slots.filters"
            class="ui-toolbar-filters d-flex flex-wrap gap-2 align-items-center"
          >
            <slot name="filters" />
          </div>
        </div>
        <div
          v-if="$slots.right"
          class="ui-toolbar-right d-flex flex-wrap gap-2 align-items-center justify-content-lg-end"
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

<style scoped>
.ui-toolbar-search {
  min-width: 220px;
  max-width: 320px;
  width: auto;
  flex: 1 1 220px;
}

@media (max-width: 991px) {
  .ui-toolbar-search {
    min-width: 0;
    max-width: none;
    width: 100%;
    flex: 1 1 100%;
  }

  .ui-toolbar-left,
  .ui-toolbar-filters,
  .ui-toolbar-right {
    width: 100%;
  }
}
</style>
