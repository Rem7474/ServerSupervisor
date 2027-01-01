<template>
  <details
    class="mb-3"
    data-test="recently-closed"
  >
    <summary class="cursor-pointer py-1 text-secondary">
      {{ t('vulnwatch.recentlyClosed', items.length) }}
    </summary>
    <div class="card mt-1">
      <ul class="list-group list-group-flush">
        <li
          v-for="item in items"
          :key="item.id"
          class="list-group-item"
        >
          <div class="d-flex flex-wrap align-items-center gap-2">
            <button
              type="button"
              class="btn btn-link p-0 text-decoration-none fw-medium text-break text-start text-wrap"
              aria-haspopup="dialog"
              @click="emit('open', item.id)"
            >
              {{ item.product }}
            </button>
            <VulnStatusBadge :status="item.status" />
          </div>
          <div class="text-secondary small text-break">
            {{ item.status_reason }}
          </div>
        </li>
      </ul>
    </div>
  </details>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { Vulnerability } from '../../../types/generated'
import VulnStatusBadge from './VulnStatusBadge.vue'

defineProps<{ items: Vulnerability[] }>()
const emit = defineEmits<{ open: [id: number] }>()
const { t } = useI18n()
</script>

