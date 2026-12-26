<template>
  <Teleport to="body">
    <div
      ref="dialog"
      class="modal modal-blur show d-block"
      role="dialog"
      aria-modal="true"
      :aria-label="title"
      data-test="route-dialog"
      @click.self="emit('close')"
    >
      <div class="modal-dialog modal-dialog-scrollable">
        <form
          class="modal-content"
          novalidate
          @submit.prevent="submit"
        >
          <div class="modal-header">
            <h2 class="modal-title">
              {{ title }}
            </h2>
            <button
              type="button"
              class="btn-close"
              :aria-label="t('common.close')"
              @click="emit('close')"
            />
          </div>
          <div class="modal-body">
            <label
              v-if="isPort"
              class="form-check form-switch mb-3"
            >
              <input
                v-model="form.enabled"
                type="checkbox"
                class="form-check-input"
              >
              <span class="form-check-label">{{ t('topology.fieldVisible') }}</span>
            </label>
            <div class="mb-3">
              <label
                class="form-label"
                :class="{ required: !isPort }"
                :for="`${id}-name`"
              >{{ t('topology.fieldName') }}</label>
              <input
                :id="`${id}-name`"
                v-model="form.name"
                type="text"
                class="form-control"
                :class="{ 'is-invalid': tried && nameMissing }"
              >
              <div
                v-if="tried && nameMissing"
                class="invalid-feedback"
              >
                {{ t('topology.required') }}
              </div>
            </div>
            <div
              v-if="!isPort"
              class="row g-3 mb-3"
            >
              <div class="col-sm-7">
                <label
                  class="form-label required"
                  :for="`${id}-host`"
                >{{ t('topology.fieldMachine') }}</label>
                <select
                  :id="`${id}-host`"
                  v-model="form.hostId"
                  class="form-select"
                  :class="{ 'is-invalid': tried && !form.hostId }"
                >
                  <option
                    v-for="host in hosts"
                    :key="host.refId"
                    :value="host.refId"
                  >
                    {{ host.name }}
                  </option>
                </select>
                <div
                  v-if="tried && !form.hostId"
                  class="invalid-feedback"
                >
                  {{ t('topology.required') }}
                </div>
              </div>
              <div class="col-sm-5">
                <label
                  class="form-label required"
                  :for="`${id}-port`"
                >{{ t('topology.fieldPort') }}</label>
                <input
                  :id="`${id}-port`"
                  v-model.number="form.internalPort"
                  type="number"
                  min="1"
                  max="65535"
                  class="form-control"
                  :class="{ 'is-invalid': tried && !isPortNumber(form.internalPort) }"
                >
                <div
                  v-if="tried && !isPortNumber(form.internalPort)"
                  class="invalid-feedback"
                >
                  {{ t('topology.portInvalid') }}
                </div>
              </div>
            </div>
            <div class="row g-3 mb-3">
              <div class="col-sm-8">
                <label
                  class="form-label"
                  :for="`${id}-domain`"
                >{{ t('topology.fieldDomain') }}</label>
                <input
                  :id="`${id}-domain`"
                  v-model.trim="form.domain"
                  type="text"
                  class="form-control"
                  placeholder="app.example.com"
                >
              </div>
              <div class="col-sm-4">
                <label
                  class="form-label"
                  :for="`${id}-path`"
                >{{ t('topology.fieldPath') }}</label>
                <input
                  :id="`${id}-path`"
                  v-model.trim="form.path"
                  type="text"
                  class="form-control"
                >
              </div>
            </div>
            <fieldset>
              <legend class="form-label">
                {{ t('topology.fieldAccess') }}
              </legend>
              <label class="form-check">
                <input
                  v-model="form.linkToProxy"
                  type="checkbox"
                  class="form-check-input"
                >
                <span class="form-check-label">{{ t('topology.flagProxy') }}</span>
              </label>
              <label class="form-check">
                <input
                  v-model="form.linkToAuthelia"
                  type="checkbox"
                  class="form-check-input"
                >
                <span class="form-check-label">{{ t('topology.flagAuth') }}</span>
              </label>
              <label class="form-check">
                <input
                  v-model="form.exposedToInternet"
                  type="checkbox"
                  class="form-check-input"
                >
                <span class="form-check-label">{{ t('topology.flagInternet') }}</span>
              </label>
            </fieldset>
            <div v-if="form.exposedToInternet">
              <label
                class="form-label"
                :for="`${id}-external`"
              >{{ t('topology.fieldExternalPort') }}</label>
              <input
                :id="`${id}-external`"
                v-model.number="form.externalPort"
                type="number"
                min="1"
                max="65535"
                class="form-control"
                :class="{ 'is-invalid': tried && externalInvalid }"
              >
              <div
                v-if="tried && externalInvalid"
                class="invalid-feedback"
              >
                {{ t('topology.portInvalid') }}
              </div>
            </div>
          </div>
          <div class="modal-footer">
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
            >
              {{ t('topology.apply') }}
            </button>
          </div>
        </form>
      </div>
    </div>
    <div class="modal-backdrop show" />
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useModalChrome } from '../../../composables/useModalChrome'
import type { ManualService } from '../lib/config'
import type { TopologyMachine } from '../lib/topology'

/** The settings of a detected port, or of a service declared by hand: what differs is the target. */
type RouteForm = ManualService & { enabled: boolean }
const props = defineProps<{ title: string; value: RouteForm; isPort: boolean; hosts: TopologyMachine[] }>()
const emit = defineEmits<{ close: []; apply: [value: RouteForm] }>()
const { t } = useI18n()
const id = useId()

const form = ref<RouteForm>({ ...props.value })
const tried = ref(false)
const isPortNumber = (value: unknown): boolean => Number.isInteger(value) && Number(value) >= 1 && Number(value) <= 65535
const nameMissing = computed(() => !props.isPort && !form.value.name.trim())
const externalInvalid = computed(() => form.value.exposedToInternet && Boolean(form.value.externalPort) && !isPortNumber(form.value.externalPort))

function submit(): void {
  tried.value = true
  if (nameMissing.value || externalInvalid.value) return
  if (!props.isPort && (!form.value.hostId || !isPortNumber(form.value.internalPort))) return
  const { exposedToInternet, externalPort, path, name } = form.value
  emit('apply', { ...form.value, name: name.trim(), path: path || '/', externalPort: (exposedToInternet && externalPort) || null })
}

const dialog = ref<HTMLElement | null>(null)
const open = ref(false)
useModalChrome(dialog, open, { onClose: () => { emit('close') } })
onMounted(() => { open.value = true })
</script>
