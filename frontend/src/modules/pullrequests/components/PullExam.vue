<template>
  <div v-if="pull.check">
    <span
      class="badge d-inline-flex align-items-center gap-1"
      :class="resultBadge(pull.check.result).class"
    >
      <component
        :is="resultBadge(pull.check.result).icon"
        :size="14"
        aria-hidden="true"
      />
      {{ resultBadge(pull.check.result).text }}
    </span>
    <span
      v-if="pull.check.outdated"
      class="d-block small text-warning mt-1"
    >{{ t('pullrequests.changedSince') }}</span>
  </div>
  <span
    v-else-if="missing"
    class="small text-secondary d-inline-flex align-items-center gap-1"
  >
    <IconClock
      v-if="missing === 'notExamined'"
      :size="14"
      aria-hidden="true"
    />
    {{ t(`pullrequests.${missing}`) }}
  </span>
  <span
    v-else
    class="text-secondary no-exam"
  >—</span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconClock } from '@tabler/icons-vue'
import type { GitPullRequest } from '../../../types/generated'
import { missingExam, resultBadge } from '../lib/pullrequests'

const props = defineProps<{ pull: GitPullRequest }>()

const { t } = useI18n()
const missing = computed(() => missingExam(props.pull))
</script>
