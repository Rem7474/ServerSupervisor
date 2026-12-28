<template>
  <div>
    <button
      type="button"
      class="btn d-md-none mb-2"
      :aria-expanded="shown"
      :aria-controls="`${uid}-filters`"
      data-test="filters-toggle"
      @click="shown = !shown"
    >
      <IconFilter
        :size="16"
        class="icon"
        aria-hidden="true"
      />
      {{ t('vulnwatch.filters') }}
      <span
        v-if="count"
        class="badge bg-primary-lt text-primary ms-2"
      >{{ count }}</span>
    </button>
    <div
      :id="`${uid}-filters`"
      class="row g-2 mb-3 align-items-end"
      :class="{ 'd-none d-md-flex': !shown }"
    >
      <div class="col-12 col-md-3">
        <label
          class="form-label"
          :for="`${uid}-product`"
        >{{ t('vulnwatch.product') }}</label>
        <select
          :id="`${uid}-product`"
          v-model="product"
          class="form-select"
          data-test="filter-product"
        >
          <option value="">
            {{ t('vulnwatch.allProducts') }}
          </option>
          <option
            v-for="name in products"
            :key="name"
            :value="name"
          >
            {{ name }}
          </option>
        </select>
      </div>
      <div class="col-12 col-md-3">
        <label
          class="form-label"
          :for="`${uid}-machine`"
        >{{ t('vulnwatch.machine') }}</label>
        <select
          :id="`${uid}-machine`"
          v-model="machine"
          class="form-select"
          data-test="filter-machine"
        >
          <option value="">
            {{ t('vulnwatch.allMachines') }}
          </option>
          <optgroup
            v-if="machines.length"
            :label="t('vulnwatch.supervised')"
          >
            <option
              v-for="name in machines"
              :key="name"
              :value="name"
            >
              {{ name }}
            </option>
          </optgroup>
          <optgroup
            v-if="locations.length"
            :label="t('vulnwatch.unsupervised')"
          >
            <option
              v-for="name in locations"
              :key="name"
              :value="name"
            >
              {{ name }}
            </option>
          </optgroup>
        </select>
      </div>
      <div class="col-12 col-md-3">
        <label
          class="form-label"
          :for="`${uid}-status`"
        >{{ t('vulnwatch.statusLabel') }}</label>
        <select
          :id="`${uid}-status`"
          v-model="status"
          class="form-select"
          data-test="filter-status"
        >
          <option
            v-for="value in STATUS_FILTERS"
            :key="value"
            :value="value"
          >
            {{ t(`vulnwatch.statusFilter.${value}`) }}
          </option>
        </select>
      </div>
      <div
        v-if="count"
        class="col-12 col-md-auto"
      >
        <button
          type="button"
          class="btn btn-ghost-secondary"
          data-test="clear-filters"
          @click="emit('clear')"
        >
          {{ t('vulnwatch.clearFilters') }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconFilter } from '@tabler/icons-vue'
import { STATUS_FILTERS, type StatusFilter } from '../lib/vulnwatch'

const product = defineModel<string>('product', { required: true })
const machine = defineModel<string>('machine', { required: true })
const status = defineModel<StatusFilter>('status', { required: true })
defineProps<{ products: string[]; machines: string[]; locations: string[]; count: number }>()
const emit = defineEmits<{ clear: [] }>()

const uid = useId()
const { t } = useI18n()
/** Phones only: the filters fold behind their button. */
const shown = ref(false)
</script>
