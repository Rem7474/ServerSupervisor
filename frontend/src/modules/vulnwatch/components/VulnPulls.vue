<template>
  <ul class="list-unstyled mb-0">
    <li
      v-for="p in pulls"
      :key="p.id"
      data-test="pull-link"
    >
      <a
        :href="p.html_url"
        target="_blank"
        rel="noopener noreferrer"
        class="text-decoration-none text-break pull-link"
      >
        <IconGitPullRequest
          :size="16"
          class="flex-shrink-0"
          aria-hidden="true"
        />
        {{ p.repository }} #{{ p.number }}
      </a>
      <span
        v-if="p.state !== 'open'"
        class="badge bg-secondary-lt text-secondary ms-2"
      >{{ t(p.state === 'merged' ? 'vulnwatch.pullMerged' : 'vulnwatch.pullClosed') }}</span>
      <!-- Written by strangers: text only. -->
      <div
        v-if="titled"
        class="small text-secondary text-break"
      >
        {{ p.title }}
      </div>
    </li>
  </ul>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconGitPullRequest } from '@tabler/icons-vue'
import type { VulnPullRequest } from '../../../types/generated'

defineProps<{
  pulls: VulnPullRequest[]
  /** With the title of each. */
  titled?: boolean
}>()

const { t } = useI18n()
</script>

<style scoped>
.pull-link {
  display: inline-flex;
  min-height: 2rem;
  align-items: center;
  gap: 0.375rem;
}
</style>
