<template>
  <PageLayout :title="t('pullrequests.title')">
    <div
      v-if="loadError"
      class="alert alert-danger"
      role="alert"
    >
      {{ loadError }}
    </div>
    <LoadingSkeleton
      v-if="loading"
      variant="list"
    />
    <PullListPanel
      v-else-if="overview"
      :overview="overview"
      :pulls="pulls"
      @open="(id) => (itemId = String(id))"
    />
    <PullDetailModal
      :id="itemId"
      :repositories="overview?.repositories ?? []"
      @close="itemId = ''"
    />
  </PageLayout>
</template>

<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import PageLayout from '../../../shared/ui/PageLayout.vue'
import PullDetailModal from '../components/PullDetailModal.vue'
import PullListPanel from '../components/PullListPanel.vue'
import { errorText } from '../lib/pullrequests'
import { invalidatePullRequests, useOverview, usePulls } from '../queries'

const { t } = useI18n()
const overviewQuery = useOverview()
const pullsQuery = usePulls()
const overview = computed(() => overviewQuery.data.value)
const pulls = computed(() => pullsQuery.data.value ?? [])
const loading = computed(() => overviewQuery.isPending.value || pullsQuery.isPending.value)
const loadError = computed(() => errorText(overviewQuery.error.value ?? pullsQuery.error.value, 'load'))
// A read that just ended brought new pull requests.
watch(() => overview.value?.refreshing, (now, before) => { if (before && !now) void invalidatePullRequests() })

const itemId = useQueryParam<string>('item', '')
</script>
