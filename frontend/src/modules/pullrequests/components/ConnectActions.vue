<template>
  <div class="d-flex flex-wrap gap-2">
    <div
      v-if="!publicUrl"
      class="alert alert-warning w-100 mb-0"
      role="status"
    >
      {{ t('pullrequests.publicUrlMissing') }}
      <router-link
        to="/settings"
        class="alert-link"
      >
        {{ t('pullrequests.openSettings') }}
      </router-link>
    </div>
    <div
      v-else-if="otherAddress"
      class="alert alert-warning w-100 mb-0 text-break"
      role="status"
    >
      {{ t('pullrequests.otherAddress') }}
      <a
        :href="`${otherAddress}/pull-requests`"
        class="alert-link"
      >{{ otherAddress }}</a>
    </div>
    <button
      type="button"
      class="btn btn-primary"
      :disabled="busy || !publicUrl || !!otherAddress"
      data-test="connect"
      @click="emit('connect')"
    >
      <IconBrandGithub
        :size="16"
        class="icon"
        aria-hidden="true"
      />
      {{ t('pullrequests.connect') }}
    </button>
    <button
      type="button"
      class="btn"
      data-test="add-by-address"
      @click="emit('add')"
    >
      <IconPlus
        :size="16"
        class="icon"
        aria-hidden="true"
      />
      {{ t('pullrequests.addByAddress') }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconBrandGithub, IconPlus } from '@tabler/icons-vue'

defineProps<{ publicUrl: string; otherAddress: string; busy: boolean }>()
const emit = defineEmits<{ connect: []; add: [] }>()

const { t } = useI18n()
</script>
