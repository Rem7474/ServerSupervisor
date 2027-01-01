<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../EmptyState.vue'
import TrafficWorldMap from './TrafficWorldMap.vue'
import { countryName } from '../../utils/countryName'
import { formatNumber } from '../../utils/formatters'

interface CountryHit {
  country?: string
  country_code?: string
  hits?: number | string
}

const props = withDefaults(defineProps<{
  countryDistribution: CountryHit[]
  mapTitle: string
  tableTitle: string
  limit?: number
}>(), { limit: 20 })

const { t } = useI18n()

/** With private addresses only, the map would be blank. */
const located = computed(() => props.countryDistribution.some((row) => row.country_code))
</script>

<template>
  <div class="row row-cards align-items-start">
    <div
      v-if="located"
      class="col-xl-8 order-2 order-md-1"
    >
      <div class="card">
        <div class="card-header">
          <h3 class="card-title mb-0">
            {{ mapTitle }}
          </h3>
        </div>
        <div class="card-body">
          <TrafficWorldMap :country-distribution="countryDistribution" />
        </div>
      </div>
    </div>

    <div
      class="order-1 order-md-2"
      :class="located ? 'col-xl-4' : 'col-12'"
    >
      <div class="card">
        <div class="card-header d-flex align-items-center justify-content-between">
          <h3 class="card-title mb-0">
            {{ tableTitle }}
          </h3>
          <span class="small text-secondary">{{ t('security.countriesCountLabel', { n: formatNumber(countryDistribution.length) }) }}</span>
        </div>
        <div class="table-responsive scroll-table">
          <table class="table table-vcenter card-table">
            <thead class="sticky-md-top">
              <tr>
                <th>{{ t('security.countryColumn') }}</th>
                <th>{{ t('security.codeColumn') }}</th>
                <th class="text-end">
                  {{ t('common.hits') }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!countryDistribution.length">
                <td colspan="3">
                  <EmptyState :title="t('security.noCountryDataTitle')" />
                </td>
              </tr>
              <tr
                v-for="item in countryDistribution.slice(0, limit)"
                :key="`country-${item.country}`"
              >
                <td class="small">
                  {{ countryName(item.country_code, item.country) || t('security.unknownCountryLabel') }}
                </td>
                <td>
                  <span class="badge bg-azure-lt text-azure">{{ item.country_code || '--' }}</span>
                </td>
                <td class="text-end">
                  {{ formatNumber(Number(item.hits) || 0) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  </div>
</template>
