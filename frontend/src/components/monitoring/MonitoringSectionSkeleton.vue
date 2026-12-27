<template>
  <!-- Takes the shape of UptimeDetailSection / SslDetailSection, so that
       nothing moves when the data lands. -->
  <div
    role="status"
    :aria-label="t('host.loadingLabel')"
  >
    <div class="row row-cards mb-3">
      <div
        v-for="n in 4"
        :key="n"
        :class="compact ? 'col-6' : 'col-6 col-md-3'"
      >
        <LoadingSkeleton
          variant="card"
          :lines="2"
        />
      </div>
    </div>

    <template v-if="kind === 'probe'">
      <LoadingSkeleton
        variant="card"
        :lines="3"
        class="mb-3"
      />
      <div class="card mb-3">
        <div
          class="card-body"
          style="height: 220px"
        >
          <LoadingSkeleton variant="chart" />
        </div>
      </div>
    </template>

    <template v-else>
      <div class="row row-cards mb-3">
        <div :class="compact ? 'col-12' : 'col-md-6'">
          <LoadingSkeleton
            variant="card"
            :lines="6"
          />
        </div>
      </div>
      <LoadingSkeleton variant="list" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import LoadingSkeleton from '../LoadingSkeleton.vue'

defineProps<{
  kind: 'probe' | 'cert'
  /** Shares the width with the other section. */
  compact?: boolean
}>()

const { t } = useI18n()
</script>
