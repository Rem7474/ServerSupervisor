<!-- The button that folds the filters of a list on a phone, with the number of filters in use. -->
<template>
  <button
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
      v-if="count"
      class="badge badge-sm badge-notification bg-blue text-blue-fg"
    >{{ count }}</span>
  </button>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconFilter } from '@tabler/icons-vue'

defineProps<{ count?: number }>()
const open = defineModel<boolean>('open', { default: false })

const { t } = useI18n()
</script>
