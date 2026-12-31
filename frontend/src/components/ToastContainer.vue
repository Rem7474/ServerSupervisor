<template>
  <Teleport to="body">
    <div
      class="toast-container position-fixed bottom-0 end-0 p-3 mb-6 mb-md-0 pe-none"
      aria-live="polite"
      :aria-label="t('common.notificationsRegionLabel')"
    >
      <div
        v-for="toast in toasts"
        :key="toast.id"
        class="toast show pe-auto"
        role="alert"
        aria-atomic="true"
        :data-type="toast.type"
      >
        <div class="toast-body d-flex align-items-center gap-2">
          <component
            :is="TONES[toast.type].icon"
            :size="16"
            class="flex-shrink-0"
            :class="TONES[toast.type].color"
          />
          <span class="flex-fill text-break">
            {{ toast.message }}
            <router-link
              v-if="toast.link"
              :to="toast.link.to"
              class="d-block fw-medium text-decoration-none py-1"
              @click="removeToast(toast.id)"
            >{{ toast.link.label }}</router-link>
          </span>
          <button
            type="button"
            class="btn-close flex-shrink-0 p-3"
            :aria-label="t('common.close')"
            @click="removeToast(toast.id)"
          />
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useGlobalToast } from '../composables/useGlobalToast'
import { IconCircleCheck, IconCircleX, IconAlertTriangle, IconInfoCircle } from '@tabler/icons-vue'

const { t } = useI18n()
const { toasts, removeToast } = useGlobalToast()

const TONES = {
  success: { icon: IconCircleCheck, color: 'text-success' },
  error: { icon: IconCircleX, color: 'text-danger' },
  warning: { icon: IconAlertTriangle, color: 'text-warning' },
  info: { icon: IconInfoCircle, color: 'text-info' },
}
</script>
