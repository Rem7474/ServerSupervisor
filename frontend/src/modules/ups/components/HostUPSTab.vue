<template>
  <div
    v-if="error"
    class="alert alert-danger"
    role="alert"
  >
    {{ error }}
  </div>
  <LoadingSkeleton
    v-if="query.isPending.value"
    variant="list"
  />
  <div
    v-else-if="list.length"
    class="row row-cards"
  >
    <div
      v-for="u in list"
      :key="u.id"
      class="col-md-6"
    >
      <UPSCard :ups="u" />
    </div>
  </div>
  <div
    v-else-if="!error"
    class="card"
  >
    <EmptyState
      :icon="IconBatteryCharging"
      :title="t('ups.hostNone')"
      :subtitle="t('ups.hostNoneHint')"
      :cta-label="t('ups.title')"
      cta-to="/ups"
    />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconBatteryCharging } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { failure, sortUPS } from '../lib/ups'
import { useHostUPS, useUPSLive } from '../queries'
import UPSCard from './UPSCard.vue'

const props = defineProps<{ hostId: string }>()
const { t } = useI18n()
const query = useHostUPS(() => props.hostId)
useUPSLive()
const list = computed(() => sortUPS(query.data.value ?? []))
const error = computed(() => failure(query.error.value, 'ups.loadError'))
</script>
