<template>
  <span
    class="badge"
    :class="content.classes"
    :title="content.title || undefined"
  >{{ content.label }}</span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useImageVersionLabels } from '../../composables/useImageVersion'
import type { VersionComparison } from '../../types/dockerContainersTab'

const props = defineProps<{
  version: VersionComparison
}>()

const { badge } = useImageVersionLabels()
const content = computed(() => badge(props.version))
</script>
