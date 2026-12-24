<template>
  <div
    v-if="open"
    ref="modalRef"
    class="modal modal-blur fade show d-block"
    tabindex="-1"
    role="dialog"
    aria-modal="true"
    :aria-labelledby="`${uid}-title`"
    @click.self="!token && emit('close')"
  >
    <div class="modal-dialog modal-dialog-centered modal-dialog-scrollable">
      <form
        class="modal-content"
        @submit.prevent="emit('submit')"
      >
        <div class="modal-header">
          <h5
            :id="`${uid}-title`"
            class="modal-title"
          >
            {{ token ? t('inventory.tokenTitle', { name }) : t('inventory.addMachine') }}
          </h5>
          <button
            v-if="!token"
            type="button"
            class="btn-close"
            :aria-label="t('common.close')"
            @click="emit('close')"
          />
        </div>
        <div
          v-if="!token"
          class="modal-body"
        >
          <p class="text-secondary">
            {{ t('inventory.addMachineHint') }}
          </p>
          <label
            :for="`${uid}-name`"
            class="form-label required"
          >{{ t('inventory.machineName') }}</label>
          <input
            :id="`${uid}-name`"
            v-model="name"
            type="text"
            class="form-control"
            maxlength="100"
            required
          >
          <div
            v-if="error"
            class="alert alert-danger mt-3 mb-0"
            role="alert"
          >
            {{ error }}
          </div>
        </div>
        <div
          v-else
          class="modal-body"
        >
          <div
            class="alert alert-warning"
            role="alert"
          >
            {{ t('inventory.tokenOnce') }}
          </div>
          <label
            :for="`${uid}-token`"
            class="form-label"
          >{{ t('inventory.tokenConfig') }}</label>
          <textarea
            :id="`${uid}-token`"
            :value="config"
            class="form-control font-monospace small"
            rows="4"
            autocomplete="off"
            spellcheck="false"
            readonly
            data-test="token-config"
          />
          <button
            type="button"
            class="btn mt-2"
            @click="copy"
          >
            <component
              :is="copied ? IconCheck : IconCopy"
              :size="16"
              class="icon me-1"
            />
            {{ copied ? t('inventory.copied') : t('inventory.copy') }}
          </button>
        </div>
        <div class="modal-footer">
          <template v-if="!token">
            <button
              type="button"
              class="btn"
              @click="emit('close')"
            >
              {{ t('common.cancel') }}
            </button>
            <button
              type="submit"
              class="btn btn-primary"
              :disabled="!name.trim() || saving"
            >
              {{ t('inventory.create') }}
            </button>
          </template>
          <button
            v-else
            type="button"
            class="btn btn-primary"
            @click="emit('close')"
          >
            {{ t('inventory.tokenDone') }}
          </button>
        </div>
      </form>
    </div>
  </div>
  <div
    v-if="open"
    class="modal-backdrop fade show"
  />
</template>

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconCheck, IconCopy } from '@tabler/icons-vue'
import { useModalChrome } from '../../../composables/useModalChrome'
import { buildInventoryConfig } from '../../../utils/agentInstall'

const name = defineModel<string>('name', { required: true })
const props = defineProps<{ open: boolean; token: string; saving: boolean; error: string }>()
const emit = defineEmits<{ submit: []; close: [] }>()
const { t } = useI18n()
const uid = useId()
const modalRef = ref<HTMLElement | null>(null)
useModalChrome(modalRef, () => props.open, { onClose: () => emit('close'), persistent: () => !!props.token })

const config = computed(() => (props.token ? buildInventoryConfig(props.token) : ''))
const copied = ref(false)
watch(() => props.token, () => { copied.value = false })

async function copy(): Promise<void> {
  try {
    await navigator.clipboard.writeText(config.value)
    copied.value = true
  } catch {
    copied.value = false
  }
}
</script>
