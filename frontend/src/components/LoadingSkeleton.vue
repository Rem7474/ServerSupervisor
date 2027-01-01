<template>
  <!-- Tabler placeholders: their glow stops by itself under prefers-reduced-motion. -->
  <div
    v-if="variant === 'kpi'"
    class="row row-cards mb-4 placeholder-glow"
    aria-hidden="true"
    data-test="loading-skeleton"
  >
    <div
      v-for="n in lines"
      :key="n"
      class="col-6 col-lg-3"
    >
      <div class="card card-sm h-100">
        <div class="card-body">
          <span class="placeholder placeholder-sm col-6 d-block mb-2" />
          <span class="placeholder placeholder-lg col-5 d-block mb-2" />
          <span class="placeholder placeholder-xs col-8 d-block" />
        </div>
      </div>
    </div>
  </div>

  <div
    v-else-if="variant === 'proxmox-cluster'"
    class="card mb-4 placeholder-glow"
    aria-hidden="true"
    data-test="loading-skeleton"
  >
    <div class="card-header d-flex align-items-center justify-content-between">
      <span class="placeholder col-3" />
      <span class="btn btn-sm disabled placeholder col-2 col-md-1" />
    </div>
    <div class="card-body">
      <div class="row g-3 mb-4">
        <div
          v-for="k in 4"
          :key="k"
          class="col-6 col-md-3"
        >
          <span class="placeholder placeholder-xs col-6 d-block mb-2" />
          <span class="placeholder placeholder-lg col-4 d-block mb-2" />
          <span class="placeholder placeholder-xs col-8 d-block" />
        </div>
      </div>
      <div class="row g-3">
        <div
          v-for="n in lines"
          :key="n"
          class="col-12 col-md-6 col-xl-4"
        >
          <span class="placeholder col-6 d-block mb-2" />
          <span class="placeholder placeholder-xs col-12 d-block mb-1" />
          <span class="placeholder placeholder-xs col-12 d-block" />
        </div>
      </div>
    </div>
  </div>

  <div
    v-else-if="variant === 'chart'"
    class="ratio ratio-21x9 placeholder-glow"
    aria-hidden="true"
    data-test="loading-skeleton"
  >
    <div class="p-2">
      <span class="placeholder w-100 h-100" />
    </div>
  </div>

  <div
    v-else-if="variant === 'donut'"
    class="w-100 p-3 text-center placeholder-glow"
    aria-hidden="true"
    data-test="loading-skeleton"
  >
    <div class="col-5 mx-auto mb-3">
      <div class="ratio ratio-1x1">
        <span class="placeholder rounded-circle" />
      </div>
    </div>
    <span
      v-for="n in 3"
      :key="n"
      class="placeholder placeholder-sm col-6 d-block mx-auto mb-2"
    />
  </div>

  <div
    v-else-if="variant === 'badge-list' || variant === 'button-group'"
    class="d-flex flex-wrap gap-2 w-100 placeholder-glow"
    aria-hidden="true"
    data-test="loading-skeleton"
  >
    <span
      v-for="n in lines"
      :key="n"
      class="col-2"
      :class="variant === 'button-group' ? 'btn disabled placeholder' : 'placeholder placeholder-lg'"
    />
  </div>

  <div
    v-else
    class="w-100 p-3 placeholder-glow"
    aria-hidden="true"
    data-test="loading-skeleton"
  >
    <span
      v-for="n in lines"
      :key="n"
      class="placeholder d-block mb-3"
      :class="[variant === 'list' ? 'placeholder-lg' : '', n === lines && variant === 'card' ? 'col-8' : 'col-12']"
    />
  </div>
</template>

<script setup lang="ts">
export interface Props {
  variant?: 'card' | 'table' | 'badge-list' | 'button-group' | 'list' | 'kpi' | 'proxmox-cluster' | 'chart' | 'donut'
  lines?: number
}

withDefaults(defineProps<Props>(), {
  variant: 'card',
  lines: 3,
})
</script>
