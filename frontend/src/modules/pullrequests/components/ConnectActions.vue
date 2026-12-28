<template>
  <div class="d-flex flex-wrap gap-2">
    <button
      type="button"
      class="btn btn-sm btn-primary"
      :disabled="busy || disabled"
      data-test="connect"
      @click="emit('connect')"
    >
      <IconBrandGithub
        :size="16"
        class="icon me-1"
        aria-hidden="true"
      />
      {{ t('pullrequests.connect') }}
    </button>
    <button
      type="button"
      class="btn btn-sm"
      data-test="add-by-address"
      @click="emit('add')"
    >
      <IconPlus
        :size="16"
        class="icon me-1"
        aria-hidden="true"
      />
      {{ t('pullrequests.addByAddress') }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconBrandGithub, IconPlus } from '@tabler/icons-vue'

defineProps<{ busy: boolean; disabled: boolean }>()
const emit = defineEmits<{ connect: []; add: [] }>()

const { t } = useI18n()
</script>
