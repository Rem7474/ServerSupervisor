<template>
  <button
    type="button"
    class="btn btn-sm btn-icon btn-ghost-secondary"
    :title="label"
    :aria-label="label"
    @click="copy"
  >
    <IconCheck
      v-if="copied"
      :size="14"
      class="text-success"
    />
    <IconCopy
      v-else
      :size="14"
    />
  </button>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconCheck, IconCopy } from '@tabler/icons-vue'

const props = defineProps<{ text: string }>()

const { t } = useI18n()
const copied = ref(false)
const label = computed(() => (copied.value ? t('host.copiedLabel') : t('host.copyLabel')))
let reset: ReturnType<typeof setTimeout> | undefined

async function copy(): Promise<void> {
  try {
    await navigator.clipboard.writeText(props.text)
  } catch {
    // Refused or unavailable (page served over plain http): the line stays
    // selectable, so nothing is claimed as copied.
    return
  }
  copied.value = true
  clearTimeout(reset)
  reset = setTimeout(() => { copied.value = false }, 1500)
}

onBeforeUnmount(() => clearTimeout(reset))
</script>
