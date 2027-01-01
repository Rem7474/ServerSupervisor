<!-- One source of the security posture: a card of the grid, or a row of the single
     card a phone shows. -->
<template>
  <div
    v-if="isPhone"
    class="card-body border-bottom"
  >
    <router-link
      :to="to"
      class="d-flex align-items-center justify-content-between fw-medium text-reset py-1"
    >
      {{ title }}
      <IconChevronRight
        :size="20"
        class="icon text-secondary"
      />
    </router-link>
    <slot />
  </div>
  <div
    v-else
    class="col-md-6 col-xl-3"
  >
    <div class="card h-100">
      <div class="card-header">
        <h3 class="card-title">
          {{ title }}
        </h3>
        <div class="card-actions">
          <router-link
            :to="to"
            class="btn btn-link"
          >
            {{ t('posture.details') }}
          </router-link>
        </div>
      </div>
      <div class="card-body">
        <slot />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconChevronRight } from '@tabler/icons-vue'
import { useMediaQuery } from '../../composables/useMediaQuery'

defineProps<{ title: string; to: string }>()

const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')
</script>
