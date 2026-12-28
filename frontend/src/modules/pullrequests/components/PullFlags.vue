<template>
  <div
    v-if="pull.draft || pull.mergeable === 'conflicting'"
    class="d-flex flex-wrap gap-1 mt-1"
  >
    <span
      v-if="pull.draft"
      class="badge bg-secondary-lt text-secondary"
    >{{ t('pullrequests.draft') }}</span>
    <span
      v-if="pull.mergeable === 'conflicting'"
      class="badge bg-warning-lt text-warning"
    >{{ t('pullrequests.conflict') }}</span>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { GitPullRequest } from '../../../types/generated'

defineProps<{ pull: GitPullRequest }>()

const { t } = useI18n()
</script>
