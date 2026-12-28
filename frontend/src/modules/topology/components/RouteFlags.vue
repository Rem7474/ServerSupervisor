<template>
  <span
    class="d-inline-flex align-items-center gap-1 flex-shrink-0"
    :class="{ 'flex-wrap': text }"
  >
    <span
      v-for="flag in flags"
      :key="flag.key"
      :class="flag.color"
      class="text-nowrap"
      :title="flag.label"
    >
      <component
        :is="flag.icon"
        :size="16"
        aria-hidden="true"
      />
      <span :class="text ? 'ms-1 me-2 small' : 'visually-hidden'">{{ flag.label }}</span>
    </span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconArrowRight, IconArrowsShuffle, IconLock, IconWorld } from '@tabler/icons-vue'
import type { TopologyRoute } from '../lib/topology'

/** How a service is reached: through the proxy, behind the sign-in page, from the Internet. */
const props = defineProps<{ route: TopologyRoute; text?: boolean }>()
const { t } = useI18n()
const flags = computed(() => {
  const { proxy, auth, internet, externalPort } = props.route
  return [
    !proxy && !internet && { key: 'local', icon: IconArrowRight, color: 'text-secondary', label: t('topology.flagLocal') },
    proxy && { key: 'proxy', icon: IconArrowsShuffle, color: 'text-primary', label: t('topology.flagProxy') },
    auth && { key: 'auth', icon: IconLock, color: 'text-purple', label: t('topology.flagAuth') },
    internet && {
      key: 'internet', icon: IconWorld, color: 'text-orange',
      label: [proxy ? t('topology.flagInternet') : t('topology.flagDirect'), externalPort && `:${externalPort}`].filter(Boolean).join(' '),
    },
  ].filter((f) => !!f)
})
</script>
