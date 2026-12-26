<template>
  <PageLayout
    :title="t('ups.title')"
    :subtitle="t('ups.subtitle')"
  >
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
        class="col-md-6 col-xl-4"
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
        :title="t('ups.none')"
        :subtitle="t(can('ups.manage') ? 'ups.noneAdmin' : 'ups.noneReader')"
        :cta-label="can('ups.manage') ? t('ups.openConnections') : ''"
        cta-to="/settings?tab=integrations"
      />
    </div>
  </PageLayout>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconBatteryCharging } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { can } from '../../../shared/auth'
import PageLayout from '../../../shared/ui/PageLayout.vue'
import UPSCard from '../components/UPSCard.vue'
import { failure, sortUPS } from '../lib/ups'
import { useUPSList, useUPSLive } from '../queries'

const { t } = useI18n()
const query = useUPSList()
useUPSLive()
const list = computed(() => sortUPS(query.data.value ?? []))
const error = computed(() => failure(query.error.value, 'ups.loadError'))
</script>
