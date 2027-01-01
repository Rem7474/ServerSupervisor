<template>
  <div class="card">
    <div
      v-if="error"
      class="alert alert-danger m-3"
      role="alert"
    >
      {{ error }}
    </div>
    <LoadingSkeleton
      v-if="query.isPending.value"
      variant="list"
    />
    <EmptyState
      v-else-if="!events.length && !error"
      :title="t('ups.noEvents')"
      :subtitle="t('ups.noEventsHint')"
    />
    <ul
      v-else
      class="list-group list-group-flush"
    >
      <li
        v-for="e in events"
        :key="e.id"
        class="list-group-item d-flex gap-2"
        data-test="event"
      >
        <span
          class="badge mt-1 flex-shrink-0"
          :class="eventClass(e.type)"
        />
        <div class="flex-fill">
          <div class="d-flex flex-wrap gap-2">
            <span class="fw-medium me-auto">{{ eventLabel(e.type) }}</span>
            <time
              class="text-secondary small"
              :datetime="e.occurred_at"
            >{{ formatDateTimeSeconds(e.occurred_at) }}</time>
          </div>
          <div class="text-secondary small">
            {{ facts(e) }}
          </div>
        </div>
      </li>
    </ul>
    <ListFooter
      append
      :shown="events.length"
      :has-more="query.hasNextPage.value"
      :loading="query.isFetching.value"
      :manual="query.isFetchNextPageError.value"
      :page-size="EVENTS_PAGE"
      @more="query.fetchNextPage()"
    />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import ListFooter from '../../../shared/ui/ListFooter.vue'
import type { UPSEvent } from '../../../types/generated'
import { formatDateTimeSeconds, formatDurationSecs } from '../../../utils/formatters'
import { eventClass, eventLabel, failure, formatMeasure } from '../lib/ups'
import { EVENTS_PAGE, useUPSEvents } from '../queries'

const props = defineProps<{ upsId: string }>()
const { t } = useI18n()
const query = useUPSEvents(() => props.upsId)
const events = computed(() => query.data.value?.pages.flat() ?? [])
const error = computed(() => failure(query.error.value, 'ups.eventsError'))

function facts(e: UPSEvent): string {
  return [
    e.duration_sec != null && t('ups.lasted', { duration: formatDurationSecs(e.duration_sec) }),
    e.battery_charge != null && t('ups.chargeAt', { value: formatMeasure(e.battery_charge, 'percent') }),
    e.runtime_sec != null && t('ups.runtimeAt', { value: formatMeasure(e.runtime_sec, 'duration') }),
    e.detail,
    e.username,
  ].filter(Boolean).join(' · ')
}
</script>
