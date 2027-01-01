<template>
  <div>
    <PageHeader
      class="mb-3 mb-md-4"
      :title="title"
      :subtitle="subtitle"
      :parent="parent"
    >
      <template
        v-if="$slots.actions"
        #actions
      >
        <slot name="actions" />
      </template>
    </PageHeader>
    <slot />
  </div>
</template>

<script setup lang="ts">
import { onUnmounted, watchEffect } from 'vue'
import PageHeader from './PageHeader.vue'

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
