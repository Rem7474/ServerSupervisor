<template>
  <div>
    <div class="page-header d-print-none mb-4">
      <router-link
        v-if="parent"
        :to="parent.to"
        class="text-decoration-none small"
      >
        <IconArrowLeft
          :size="14"
          class="icon"
        />
        {{ parent.label }}
      </router-link>
      <h1 class="page-title text-break">
        {{ title }}
      </h1>
      <div
        v-if="subtitle"
        class="text-muted small mt-1"
      >
        {{ subtitle }}
      </div>
    </div>
    <slot />
  </div>
</template>

<script setup lang="ts">
import { onUnmounted, watchEffect } from 'vue'
import { IconArrowLeft } from '@tabler/icons-vue'

const APP_NAME = 'ServerSupervisor'

const props = defineProps<{
  /** Heading of the page, and title of the browser tab. */
  title: string
  subtitle?: string
  /** The page this one belongs to. */
  parent?: { label: string; to: string }
}>()

let tabTitle = ''
watchEffect(() => {
  tabTitle = `${props.title} · ${APP_NAME}`
  document.title = tabTitle
})
// The next page may have set its own title already.
onUnmounted(() => {
  if (document.title === tabTitle) document.title = APP_NAME
})
</script>
