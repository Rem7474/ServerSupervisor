<template>
  <div class="d-flex align-items-center gap-1 flex-wrap small">
    <code>{{ version?.running_version || tag }}</code>
    <span
      v-if="version && !version.running_version && version.running_built_at"
      class="text-secondary text-nowrap"
    >{{ builtOn(version.running_built_at) }}</span>
    <DockerVersionBadge
      v-if="version"
      :version="version"
    />
  </div>
</template>

<script setup lang="ts">
import DockerVersionBadge from './DockerVersionBadge.vue'
import { useImageVersionLabels } from '../../composables/useImageVersion'
import type { VersionComparison } from '../../types/dockerContainersTab'

defineProps<{ tag?: string; version: VersionComparison | null }>()

const { builtOn } = useImageVersionLabels()
</script>
