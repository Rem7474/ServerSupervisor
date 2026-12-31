<template>
  <template v-if="open">
    <div
      ref="modalRef"
      class="modal modal-blur fade show d-block"
      tabindex="-1"
      role="dialog"
      aria-modal="true"
      :aria-labelledby="`${uid}-title`"
    >
      <component
        :is="submits ? 'form' : 'div'"
        class="modal-dialog modal-dialog-centered modal-dialog-scrollable modal-fullscreen-sm-down"
        :class="{ 'modal-lg': large }"
        @submit.prevent="emit('submit')"
      >
        <div class="modal-content">
          <div class="modal-header">
            <h2
              :id="`${uid}-title`"
              class="modal-title text-break"
            >
              {{ title }}
            </h2>
            <button
              type="button"
              class="btn-close"
              :aria-label="t('common.close')"
              @click="emit('close')"
            />
          </div>
          <div
            v-if="$slots.toolbar"
            class="modal-header"
          >
            <slot name="toolbar" />
          </div>
          <div class="modal-body">
            <slot />
          </div>
          <div class="modal-footer">
            <slot name="footer">
              <button
                type="button"
                class="btn"
                @click="emit('close')"
              >
                {{ t('common.close') }}
              </button>
            </slot>
          </div>
        </div>
      </component>
    </div>
    <div class="modal-backdrop fade show" />
  </template>
</template>

<script setup lang="ts">
import { ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useModalChrome } from '../../../composables/useModalChrome'

const props = defineProps<{
  open: boolean
  title: string
  large?: boolean
  /** The dialog is a form: Enter and a submit button send it. */
  submits?: boolean
}>()
const emit = defineEmits<{ close: []; submit: [] }>()

const uid = useId()
const { t } = useI18n()
const modalRef = ref<HTMLElement | null>(null)
useModalChrome(modalRef, () => props.open, { onClose: () => emit('close'), autoFocus: 'first' })
</script>
