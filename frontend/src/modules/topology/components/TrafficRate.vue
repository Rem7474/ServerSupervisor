<template>
  <span class="text-nowrap">
    <template v-if="rate">
      <IconArrowDown
        :size="14"
        aria-hidden="true"
      /><span class="visually-hidden">{{ t('topology.received') }} </span>{{ t('topology.perSecond', { value: formatBytes(rate.rx) }) }}
      <IconArrowUp
        :size="14"
        class="ms-1"
        aria-hidden="true"
      /><span class="visually-hidden">{{ t('topology.sent') }} </span>{{ t('topology.perSecond', { value: formatBytes(rate.tx) }) }}
    </template>
    <span
      v-else
      class="text-secondary"
      :title="t('topology.rateUnknownHint')"
    >{{ t('topology.rateUnknown') }}</span>
  </span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconArrowDown, IconArrowUp } from '@tabler/icons-vue'
import { formatBytes } from '../../../utils/formatters'
import type { TrafficSample } from '../lib/topology'

defineProps<{ rate: TrafficSample['rate'] | undefined }>()
const { t } = useI18n()
</script>
