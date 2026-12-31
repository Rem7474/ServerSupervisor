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
      <div class="modal-dialog modal-dialog-scrollable modal-fullscreen-sm-down">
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
              class="mb-3"
            >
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
            <fieldset class="mb-3">
              <legend class="form-label">
                {{ t('topology.accessQuestion') }}
              </legend>
              <label
                v-for="choice in choices"
                :key="choice.key"
                class="form-check"
              >
                <input
                  v-model="access"
                  type="radio"
                  class="form-check-input"
                  :value="choice.key"
                  :data-test="`access-${choice.key}`"
                >
                <span class="form-check-label">{{ choice.label }}</span>
                <span
                  v-if="choice.hint"
                  class="form-check-description"
                >{{ choice.hint }}</span>
              </label>
            </fieldset>
            <template v-if="access !== 'auto'">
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
                    autocapitalize="none"
                    autocorrect="off"
                    spellcheck="false"
                    inputmode="url"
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
                    autocapitalize="none"
                    autocorrect="off"
                    spellcheck="false"
                  >
                </div>
              </div>
            </template>
            <template v-if="access !== 'auto' || served">
              <label class="form-check">
                <input
                  v-model="flags.internet"
                  type="checkbox"
                  class="form-check-input"
                  data-test="field-internet"
                >
                <span class="form-check-label">{{ t('topology.flagInternet') }}</span>
                <span
                  v-if="origin('internet')"
                  class="form-check-description"
                  data-test="origin-internet"
                >{{ origin('internet') }}</span>
              </label>
              <label
                v-if="access !== 'direct'"
                class="form-check"
              >
                <input
                  v-model="flags.auth"
                  type="checkbox"
                  class="form-check-input"
                  data-test="field-auth"
                >
                <span class="form-check-label">{{ t('topology.flagAuth') }}</span>
                <span
                  v-if="origin('auth')"
                  class="form-check-description"
                  data-test="origin-auth"
                >{{ origin('auth') }}</span>
              </label>
              <div v-if="flags.internet && access !== 'auto'">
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
            </template>
          </div>
          <div
            v-if="error"
            class="alert alert-danger mx-3 mb-0"
            role="alert"
          >
            {{ error }}
          </div>
          <div class="modal-footer">
            <button
              v-if="removable"
              type="button"
              class="btn btn-ghost-danger me-auto"
              :disabled="saving"
              @click="emit('remove')"
            >
              {{ t('common.delete') }}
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
              <span
                v-if="saving"
                class="spinner-border spinner-border-sm me-2"
                aria-hidden="true"
              />{{ t('common.save') }}
            </button>
          </div>
        </form>
      </div>
    </div>
    <div class="modal-backdrop show" />
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, useId, reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import { useModalChrome } from '../../../composables/useModalChrome'
import type { ProxyAccess, RouteForm, Served } from '../lib/useMachineEditing'

/** The settings of a detected port, or of a port added by hand, which has a number to give. */
const props = defineProps<{ title: string; value: RouteForm; isPort: boolean; served?: Served; removable?: boolean; error?: string; saving?: boolean }>()
const emit = defineEmits<{ close: []; apply: [value: RouteForm, access?: ProxyAccess]; remove: [] }>()
const { t } = useI18n()
const id = useId()

const form = ref<RouteForm>({ ...props.value })
const tried = ref(false)

/** `auto` says nothing of the port: what is detected stands. */
type Access = 'auto' | 'proxy' | 'direct'
function initialAccess(): Access {
  const v = props.value
  if (v.direct) return 'direct'
  // A port the proxy leads to already goes through it.
  if (props.served) return 'auto'
  if (v.linkToProxy || v.linkToAuthelia || (v.domain && !v.exposedToInternet)) return 'proxy'
  return v.exposedToInternet ? 'direct' : 'auto'
}
const initial = initialAccess()
const access = ref<Access>(initial)
// The access declared for the port, and that of the domains of the proxy: two different things.
const declared = reactive({ internet: props.value.exposedToInternet, auth: props.value.linkToAuthelia })
const detected = reactive({ internet: props.served?.internet ?? false, auth: props.served?.auth ?? false })
const flags = computed(() => (props.served && access.value === 'auto' ? detected : declared))

/** Whether what is ticked is what the proxy says, or an exception; nothing where the proxy has no say. */
function origin(field: 'internet' | 'auth'): string {
  const served = props.served
  if (!served || access.value !== 'auto') return ''
  const manual = detected[field] === served[field] ? served.manual[field] : served.hosts.some((h) => h[field] !== detected[field])
  return t(manual ? 'topology.flagManual' : 'topology.flagAutomatic')
}

const choices = computed(() => [
  props.served
    ? { key: 'auto', label: t('topology.accessDetected'), hint: props.served.domains.join(', ') }
    : { key: 'auto', label: t('topology.accessNone'), hint: '' },
  ...(props.served ? [] : [{ key: 'proxy', label: t('topology.flagProxy'), hint: '' }]),
  { key: 'direct', label: t(props.served ? 'topology.accessAlsoDirect' : 'topology.accessDirect'), hint: '' },
])
const isPortNumber = (value: unknown): boolean => Number.isInteger(value) && Number(value) >= 1 && Number(value) <= 65535
const nameMissing = computed(() => !props.isPort && !form.value.name.trim())
const externalInvalid = computed(() => access.value !== 'auto' && declared.internet && Boolean(form.value.externalPort) && !isPortNumber(form.value.externalPort))

/** The settings of the port for the access chosen. */
function accessSettings() {
  const v = form.value
  switch (access.value) {
    case 'proxy':
      return { linkToProxy: true, linkToAuthelia: declared.auth, exposedToInternet: declared.internet, direct: false }
    case 'direct':
      return { linkToProxy: false, linkToAuthelia: false, exposedToInternet: declared.internet, direct: true }
    default:
      // Leaving an access takes back what it said; else nothing is touched.
      return initial === 'auto' ? {} : { linkToProxy: false, linkToAuthelia: false, exposedToInternet: false, direct: false, domain: '', path: '/', externalPort: v.externalPort && null }
  }
}

/** What was changed of the access to the domains of the proxy. */
function changedAccess(): ProxyAccess | undefined {
  const served = props.served
  if (!served || access.value !== 'auto') return undefined
  return {
    ...(detected.internet !== served.internet && { internet: detected.internet }),
    ...(detected.auth !== served.auth && { auth: detected.auth }),
  }
}

function submit(): void {
  tried.value = true
  if (nameMissing.value || externalInvalid.value) return
  if (!props.isPort && !isPortNumber(form.value.internalPort)) return
  const value = { ...form.value, ...accessSettings() }
  const externalPort = (value.exposedToInternet && value.externalPort) || null
  emit('apply', { ...value, name: value.name.trim(), path: value.path || '/', externalPort }, changedAccess())
}

const dialog = ref<HTMLElement | null>(null)
const open = ref(false)
useModalChrome(dialog, open, { onClose: () => { emit('close') } })
onMounted(() => { open.value = true })
</script>

<style scoped>
/* A choice is a target for a finger too. */
.form-check {
  min-height: 2rem;
  padding-block: 0.375rem;
}
</style>
