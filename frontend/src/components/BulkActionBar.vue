<template>
  <Teleport to="body">
    <!-- On a phone, last child of the page and sticky: it floats over the list,
         and takes its own room once the end is reached. -->
    <div
      v-if="count > 0"
      class="d-flex justify-content-center p-2 pe-none"
      :class="isPhone ? 'sticky-bottom' : 'fixed-bottom mb-3'"
    >
      <div
        class="card shadow-lg pe-auto"
        role="toolbar"
        :aria-label="t('common.bulkActionsAriaLabel', { label: countLabel })"
      >
        <div class="card-body d-flex flex-wrap align-items-center gap-2 p-2">
          <span class="d-flex align-items-center gap-1 fw-semibold me-auto">
            <IconCheck
              :size="16"
              class="icon"
            />
            {{ countLabel }}
          </span>

          <button
            type="button"
            class="btn-close order-md-2"
            :aria-label="t('common.bulkClearSelectionAriaLabel')"
            @click="$emit('clear')"
          />

          <div class="btn-list justify-content-center col-12 col-md-auto order-md-1">
            <slot />
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconCheck } from '@tabler/icons-vue'
import { useMediaQuery } from '../composables/useMediaQuery'

const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')

const props = defineProps<{
  count: number
  /** What is selected, counted ("2 hôtes sélectionnés"); items by default. */
  label?: string
}>()
defineEmits<{ clear: [] }>()

const countLabel = computed(() => props.label ?? t('common.bulkSelectedCountLabel', { count: props.count }, props.count))
</script>
