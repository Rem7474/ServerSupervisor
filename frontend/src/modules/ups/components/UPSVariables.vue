<template>
  <div class="card">
    <div class="card-header">
      <input
        v-model="search"
        type="search"
        class="form-control"
        :placeholder="t('common.search')"
        :aria-label="t('ups.searchVariables')"
        autocapitalize="none"
        autocorrect="off"
        spellcheck="false"
        enterkeyhint="search"
      >
    </div>
    <div class="list-group list-group-flush">
      <div
        v-for="v in shown"
        :key="v.name"
        class="list-group-item d-flex flex-wrap column-gap-3 py-2"
      >
        <span class="font-monospace small text-secondary text-break me-auto">{{ v.name }}</span>
        <span class="text-break">{{ v.value || '—' }}</span>
      </div>
    </div>
    <EmptyState
      v-if="!shown.length"
      :title="t(variables.length ? 'ups.noVariableMatch' : 'ups.noVariables')"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../../../components/EmptyState.vue'
import type { UPSVariable } from '../../../types/generated'

const props = defineProps<{ variables: UPSVariable[] }>()
const { t } = useI18n()
const search = ref('')
const shown = computed(() => {
  const wanted = search.value.trim().toLowerCase()
  return wanted ? props.variables.filter((v) => `${v.name} ${v.value}`.toLowerCase().includes(wanted)) : props.variables
})
</script>
