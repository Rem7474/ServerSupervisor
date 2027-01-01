<template>
  <div class="row row-cards mb-3">
    <div class="col-4">
      <a
        href="#"
        role="button"
        class="card card-sm card-link h-100 text-reset text-decoration-none"
        :class="{ 'active': active === 'probe' }"
        :aria-pressed="active === 'probe'"
        @click.prevent="$emit('filter', 'probe')"
        @keydown.space.prevent="$emit('filter', 'probe')"
      >
        <div class="card-body px-2 px-sm-3">
          <div class="subheader">
            <span class="d-none d-sm-inline">{{ t('monitoring.downProbesLabel') }}</span>
            <span class="d-sm-none">{{ t('monitoring.downProbesLabelShort') }}</span>
          </div>
          <div
            class="h2 mb-0 mt-1"
            :class="downCount > 0 ? 'text-danger' : 'text-success'"
          >
            {{ downCount }}
          </div>
        </div>
      </a>
    </div>
    <div class="col-4">
      <a
        href="#"
        role="button"
        class="card card-sm card-link h-100 text-reset text-decoration-none"
        :class="{ 'active': active === 'ssl' }"
        :aria-pressed="active === 'ssl'"
        @click.prevent="$emit('filter', 'ssl')"
        @keydown.space.prevent="$emit('filter', 'ssl')"
      >
        <div class="card-body px-2 px-sm-3">
          <div class="subheader">
            <span class="d-none d-sm-inline">{{ t('monitoring.certsExpiringLabel') }}</span>
            <span class="d-sm-none">{{ t('monitoring.certsExpiringLabelShort') }}</span>
          </div>
          <div
            class="h2 mb-0 mt-1"
            :class="expiringCount > 0 ? 'text-warning' : 'text-success'"
          >
            {{ expiringCount }}
          </div>
        </div>
      </a>
    </div>
    <div class="col-4">
      <a
        href="#"
        role="button"
        class="card card-sm card-link h-100 text-reset text-decoration-none"
        @click.prevent="$emit('filter', null)"
        @keydown.space.prevent="$emit('filter', null)"
      >
        <div class="card-body px-2 px-sm-3">
          <div class="subheader">
            <span class="d-none d-sm-inline">{{ t('monitoring.totalMonitoredLabel') }}</span>
            <span class="d-sm-none">{{ t('monitoring.totalMonitoredLabelShort') }}</span>
          </div>
          <div class="h2 mb-0 mt-1">
            {{ totalMonitored }}
          </div>
        </div>
      </a>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{
  downCount: number
  expiringCount: number
  totalMonitored: number
  active?: 'all' | 'probe' | 'ssl' | null
}>()

defineEmits<{ filter: [type: 'probe' | 'ssl' | null] }>()

const { t } = useI18n()
</script>
