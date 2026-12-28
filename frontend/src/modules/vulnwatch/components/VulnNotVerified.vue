<template>
  <details
    v-if="entries.length"
    class="mt-2"
    data-test="not-verified"
  >
    <summary class="not-verified-toggle">
      {{ t('vulnwatch.notVerified', entries.length) }}
    </summary>
    <ul class="mb-0 mt-1 ps-3">
      <li
        v-for="(entry, i) in entries"
        :key="i"
        class="text-break"
      >
        {{ entry }}
      </li>
    </ul>
  </details>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{ entries: string[] }>()
const { t } = useI18n()
</script>

<style scoped>
.not-verified-toggle {
  cursor: pointer;
  min-height: 2rem;
  line-height: 2rem;
}
</style>
