<template>
  <span>
    <template
      v-for="(domain, i) in domains"
      :key="domain"
    >{{ i ? ', ' : '' }}<a
      v-if="!domain.includes('*')"
      :href="`https://${domain}${path === '/' ? '' : path}`"
      target="_blank"
      rel="noopener noreferrer"
      class="text-decoration-none text-break topology-domain"
    >{{ domain }}</a><span
      v-else
      class="text-break"
    >{{ domain }}</span></template>
  </span>
</template>

<script setup lang="ts">
withDefaults(defineProps<{ domains: string[]; path?: string }>(), { path: '/' })
</script>

<style scoped>
/* A target for a finger, without spreading the text. */
.topology-domain {
  display: inline-block;
  min-height: 2rem;
  line-height: 2rem;
}
</style>
