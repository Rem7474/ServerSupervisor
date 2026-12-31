<template>
  <!-- Appended to the body when it opens, so that it comes after whatever opened it.
       Its backdrop is inside: both stay above that dialog. -->
  <Teleport
    v-if="dialog.isOpen.value"
    to="body"
  >
    <div
      ref="modalRef"
      class="modal modal-blur fade show d-block"
      tabindex="-1"
      role="dialog"
      aria-modal="true"
    >
      <div class="modal-backdrop fade show z-1" />
      <div class="modal-dialog modal-sm modal-dialog-centered z-2">
        <div class="modal-content">
          <div :class="['modal-status', dialog.destructive.value || dialog.variant.value === 'danger' ? 'bg-danger' : 'bg-warning']" />
          <div class="modal-body text-center py-4">
            <IconAlertTriangle
              v-if="dialog.destructive.value || dialog.variant.value === 'danger'"
              :size="24"
              class="icon mb-2 text-danger icon-lg"
            />
            <IconAlertTriangle
              v-else
              :size="24"
              class="icon mb-2 text-warning icon-lg"
            />
            <h3 class="text-break">
              {{ dialog.title.value }}
            </h3>
            <div class="text-secondary text-break">
              <div
                v-for="(line, i) in dialog.message.value.split('\n')"
                :key="i"
                :class="{ 'mt-3': !line }"
              >
                {{ line }}
              </div>
            </div>

            <div
              v-if="dialog.requiredText.value"
              class="mt-3 text-start"
            >
              <div class="text-secondary small mb-1 text-break">
                {{ t('common.confirmTypePrefix') }} <strong class="text-body">{{ dialog.requiredText.value }}</strong> {{ t('common.confirmTypeSuffix') }}
              </div>
              <input
                ref="inputRef"
                v-model="typedText"
                type="text"
                class="form-control"
                :placeholder="dialog.requiredText.value"
                autocomplete="off"
                autocapitalize="none"
                autocorrect="off"
                spellcheck="false"
                @keyup.enter="tryConfirm"
              >
            </div>
          </div>
          <div class="modal-footer">
            <div class="w-100 d-flex gap-2">
              <button
                type="button"
                class="btn link-secondary w-100 text-wrap text-break"
                @click="handleCancel"
              >
                {{ dialog.cancelLabel.value }}
              </button>
              <button
                type="button"
                :disabled="!!dialog.requiredText.value && typedText !== dialog.requiredText.value"
                :class="['btn', 'w-100', 'text-wrap', 'text-break', dialog.destructive.value || dialog.variant.value === 'danger' ? 'btn-danger' : 'btn-warning']"
                @click="tryConfirm"
              >
                {{ dialog.okLabel.value }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { ref, watch, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconAlertTriangle } from '@tabler/icons-vue'
import { useConfirmDialog } from '../composables/useConfirmDialog'
import { useModalChrome } from '../composables/useModalChrome'

const { t } = useI18n()
const dialog = useConfirmDialog()
const typedText = ref('')
const inputRef = ref<HTMLInputElement | null>(null)
const modalRef = ref<HTMLElement | null>(null)

useModalChrome(modalRef, () => dialog.isOpen.value, { onClose: handleCancel })

watch(dialog.isOpen, (val) => {
  if (val) {
    typedText.value = ''
    if (dialog.requiredText.value) {
      nextTick(() => inputRef.value?.focus())
    }
  }
})

function tryConfirm(): void {
  if (dialog.requiredText.value && typedText.value !== dialog.requiredText.value) return
  typedText.value = ''
  dialog.onConfirm()
}

function handleCancel(): void {
  typedText.value = ''
  dialog.onCancel()
}
</script>
