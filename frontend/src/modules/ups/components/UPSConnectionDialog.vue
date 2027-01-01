<template>
  <div
    v-if="open"
    ref="modalRef"
    class="modal modal-blur fade show d-block"
    tabindex="-1"
    role="dialog"
    aria-modal="true"
    :aria-labelledby="`${uid}-title`"
  >
    <div class="modal-dialog modal-dialog-centered modal-dialog-scrollable modal-fullscreen-sm-down">
      <form
        class="modal-content"
        @submit.prevent="emit('submit')"
      >
        <div class="modal-header">
          <h5
            :id="`${uid}-title`"
            class="modal-title"
          >
            {{ editing ? t('ups.editAria', { name: editing.name }) : t('ups.addConnection') }}
          </h5>
          <button
            type="button"
            class="btn-close"
            :aria-label="t('common.close')"
            @click="emit('close')"
          />
        </div>
        <div class="modal-body">
          <div class="mb-3">
            <label
              :for="`${uid}-name`"
              class="form-label required"
            >{{ t('ups.fieldName') }}</label>
            <input
              :id="`${uid}-name`"
              v-model="form.name"
              type="text"
              class="form-control"
              maxlength="255"
              required
            >
          </div>
          <div class="row g-2 mb-3">
            <div class="col-8">
              <label
                :for="`${uid}-host`"
                class="form-label required"
              >{{ t('ups.fieldHost') }}</label>
              <input
                :id="`${uid}-host`"
                v-model.trim="form.host"
                type="text"
                class="form-control"
                autocapitalize="off"
                autocomplete="off"
                spellcheck="false"
                required
                autocorrect="off"
                inputmode="url"
              >
            </div>
            <div class="col-4">
              <label
                :for="`${uid}-port`"
                class="form-label"
              >{{ t('ups.fieldPort') }}</label>
              <input
                :id="`${uid}-port`"
                v-model.number="form.port"
                type="number"
                class="form-control"
                min="1"
                max="65535"
                required
              >
            </div>
          </div>
          <div class="mb-3">
            <label
              :for="`${uid}-user`"
              class="form-label"
            >{{ t('ups.fieldUser') }}</label>
            <input
              :id="`${uid}-user`"
              v-model.trim="form.username"
              type="text"
              class="form-control"
              autocapitalize="off"
              autocomplete="off"
              spellcheck="false"
              autocorrect="off"
            >
            <div class="form-hint">
              {{ t('ups.fieldUserHint') }}
            </div>
          </div>
          <div class="mb-3">
            <label
              :for="`${uid}-password`"
              class="form-label"
            >{{ t('ups.fieldPassword') }}</label>
            <input
              :id="`${uid}-password`"
              v-model="form.password"
              type="password"
              class="form-control"
              autocomplete="new-password"
              :placeholder="editing?.has_password ? t('ups.passwordKept') : ''"
            >
            <div class="form-hint">
              {{ t('ups.fieldPasswordHint') }}
            </div>
          </div>
          <div class="mb-3">
            <label
              :for="`${uid}-interval`"
              class="form-label"
            >{{ t('ups.fieldInterval') }}</label>
            <input
              :id="`${uid}-interval`"
              v-model.number="form.poll_interval_sec"
              type="number"
              class="form-control"
              min="5"
              max="300"
              required
            >
            <div class="form-hint">
              {{ t('ups.fieldIntervalHint') }}
            </div>
          </div>
          <label class="form-check form-switch">
            <input
              v-model="form.enabled"
              class="form-check-input"
              type="checkbox"
            >
            <span class="form-check-label">{{ t('ups.fieldEnabled') }}</span>
          </label>
          <div
            v-if="tested"
            class="alert mt-3 mb-0"
            :class="tested.success ? 'alert-success' : 'alert-danger'"
            :role="tested.success ? 'status' : 'alert'"
            data-test="test-result"
          >
            <template v-if="tested.success">
              <div>{{ t('ups.testFound', { n: tested.ups.length }, tested.ups.length) }}</div>
              <ul
                v-if="tested.ups.length"
                class="mb-1"
              >
                <li
                  v-for="u in tested.ups"
                  :key="u.name"
                  class="text-break"
                >
                  {{ u.name }}<template v-if="u.description">
                    · {{ u.description }}
                  </template>
                </li>
              </ul>
              <div
                v-if="form.username"
                class="small"
              >
                {{ t('ups.testCredentials') }}
              </div>
            </template>
            <template v-else>
              {{ connectionReason(tested.reason) }}
            </template>
          </div>
          <div
            v-if="error"
            class="alert alert-danger mt-3 mb-0"
            role="alert"
          >
            {{ error }}
          </div>
        </div>
        <div class="modal-footer">
          <button
            type="button"
            class="btn me-auto"
            :disabled="testing || !form.host"
            data-test="test-connection"
            @click="emit('test')"
          >
            {{ testing ? t('ups.testing') : t('ups.test') }}
          </button>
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
            :disabled="saving"
          >
            {{ t('common.save') }}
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
import { ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useModalChrome } from '../../../composables/useModalChrome'
import type { UPSConnection, UPSConnectionRequest, UPSConnectionTest } from '../../../types/generated'
import { connectionReason } from '../lib/ups'

const form = defineModel<UPSConnectionRequest>('form', { required: true })
const props = defineProps<{
  open: boolean
  editing: UPSConnection | null
  saving: boolean
  testing: boolean
  error: string
  tested: UPSConnectionTest | null
}>()
const emit = defineEmits<{ submit: []; test: []; close: [] }>()
const { t } = useI18n()
const uid = useId()
const modalRef = ref<HTMLElement | null>(null)
useModalChrome(modalRef, () => props.open, { onClose: () => emit('close') })
</script>
