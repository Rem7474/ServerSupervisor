<!-- The top of a page: where it belongs, its title, its actions on the title line.
     On a phone only the page it belongs to and the title stay. -->
<template>
  <div class="page-header d-print-none mt-0 mt-md-4">
    <div class="row g-2 align-items-center">
      <div class="col">
        <router-link
          v-if="back"
          :to="back.to"
          class="text-decoration-none small d-inline-block py-1 py-md-0"
          :class="{ 'd-md-none': crumbs }"
        >
          <IconArrowLeft
            :size="16"
            class="icon me-1"
          />{{ back.label }}
        </router-link>
        <div
          v-if="crumbs"
          class="page-pretitle d-none d-md-block"
        >
          <template
            v-for="(crumb, index) in crumbs"
            :key="index"
          >
            <span
              v-if="index > 0"
              class="text-muted mx-1"
            >/</span>
            <router-link
              v-if="crumb.to"
              :to="crumb.to"
              class="text-decoration-none"
            >
              {{ crumb.label }}
            </router-link>
            <span v-else>{{ crumb.label }}</span>
          </template>
        </div>
        <div class="d-flex flex-wrap align-items-center gap-2">
          <h1 class="page-title text-break">
            {{ title }}
          </h1>
          <slot name="badges" />
        </div>
        <div
          v-if="subtitle"
          class="text-secondary d-none d-md-block"
        >
          {{ subtitle }}
        </div>
        <slot />
      </div>
      <div
        v-if="$slots.actions"
        class="col-auto d-flex align-items-center gap-2"
      >
        <slot name="actions" />
      </div>
      <div
        v-if="$slots.toolbar"
        class="col-12 col-md-auto"
      >
        <slot name="toolbar" />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { IconArrowLeft } from '@tabler/icons-vue'

interface Crumb { label: string; to?: string }

const props = defineProps<{
  title: string
  /** Shown from 768 px. What a phone needs too goes in the default slot. */
  subtitle?: string
  /** Path to the page, shown from 768 px. */
  crumbs?: Crumb[]
  /** The page this one belongs to. By default, the last linked crumb but the dashboard. */
  parent?: { label: string; to: string }
}>()

const back = computed(() => {
  if (props.parent) return props.parent
  const crumb = props.crumbs?.filter((c) => c.to && c.to !== '/').pop()
  return crumb?.to ? { label: crumb.label, to: crumb.to } : undefined
})
</script>
