<template>
  <div class="card mb-4">
    <div class="card-header">
      <h3 class="card-title">
        {{ t('host.editHostTitle') }}
      </h3>
    </div>
    <div class="card-body">
      <form
        class="row g-3"
        @submit.prevent="saveEdit"
      >
        <div class="col-md-6">
          <label
            :for="`${uid}-1`"
            class="form-label"
          >{{ t('host.nameLabel') }}</label>
          <input
            :id="`${uid}-1`"
            v-model="editForm.name"
            type="text"
            class="form-control"
            required
          >
        </div>
        <div class="col-md-6">
          <label
            :for="`${uid}-2`"
            class="form-label"
          >Hostname</label>
          <input
            :id="`${uid}-2`"
            v-model="editForm.hostname"
            type="text"
            class="form-control"
            required
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
            inputmode="url"
          >
        </div>
        <div class="col-md-6">
          <label
            :for="`${uid}-3`"
            class="form-label"
          >{{ t('host.ipAddressLabel') }}</label>
          <input
            :id="`${uid}-3`"
            v-model="editForm.ip_address"
            type="text"
            class="form-control"
            required
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
            inputmode="url"
          >
        </div>
        <div class="col-md-6">
          <label
            :for="`${uid}-4`"
            class="form-label"
          >OS</label>
          <input
            :id="`${uid}-4`"
            v-model="editForm.os"
            type="text"
            class="form-control"
            required
          >
        </div>
        <div class="col-12">
          <label
            :for="`${uid}-5`"
            class="form-label"
          >Tags</label>
          <input
            :id="`${uid}-5`"
            v-model="editForm.tags"
            type="text"
            class="form-control"
            placeholder="prod, site-lyon"
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
          >
          <div class="form-hint">
            {{ t('host.tagsHint') }}
          </div>
        </div>
        <div
          v-if="editError"
          class="col-12"
        >
          <div class="alert alert-danger py-2 mb-0">
            {{ editError }}
          </div>
        </div>
        <div class="col-12 d-flex justify-content-end gap-2">
          <button
            type="button"
            class="btn"
            :disabled="saving"
            @click="$emit('close')"
          >
            {{ t('host.cancel') }}
          </button>
          <button
            type="submit"
            class="btn btn-primary"
            :disabled="saving"
          >
            {{ saving ? t('host.savingLabel') : t('host.saveLabel') }}
          </button>
        </div>
        <div class="col-12">
          <div class="border-top pt-3 mt-2">
            <div class="d-flex flex-column flex-md-row align-items-md-center justify-content-between gap-2">
              <div>
                <div class="fw-semibold">
                  {{ t('host.agentApiKeyTitle') }}
                </div>
                <div class="text-secondary small">
                  {{ t('host.regenerateKeyHint') }}
                </div>
              </div>
              <button
                type="button"
                class="btn btn-outline-warning"
                :disabled="rotateKeyLoading"
                @click="rotateHostKey"
              >
                {{ rotateKeyLoading ? t('host.regeneratingLabel') : t('host.regenerateKeyButton') }}
              </button>
            </div>
            <div
              v-if="rotateKeyResult"
              class="alert alert-info mt-3 mb-0"
              role="alert"
            >
              <div class="fw-semibold mb-2">
                {{ t('host.newKeyGeneratedTitle') }}
              </div>
              <div class="text-secondary small mb-2">
                {{ t('host.copyNowWarning') }}
              </div>
              <div class="d-flex align-items-center gap-2 mb-3">
                <div class="bg-dark rounded p-2 flex-fill">
                  <code class="text-light">{{ rotateKeyResult.api_key }}</code>
                </div>
                <button
                  type="button"
                  class="btn"
                  @click="copyRotatedKey"
                >
                  {{ rotateCopiedKey ? t('host.copiedLabel') : t('host.copyLabel') }}
                </button>
              </div>
              <div class="d-flex align-items-center justify-content-between mb-1">
                <div class="text-secondary small">
                  {{ t('host.installCommandLabel') }}
                </div>
                <button
                  type="button"
                  class="btn btn-sm"
                  @click="copyRotatedInstallCmd"
                >
                  {{ rotateCopiedInstallCmd ? t('host.copiedLabel') : t('host.copyLabel') }}
                </button>
              </div>
              <pre class="bg-dark text-light p-2 rounded small mb-3 text-wrap">{{ rotatedInstallCmd }}</pre>
              <div class="d-flex align-items-center justify-content-between mb-1">
                <div class="text-secondary small">
                  {{ t('host.agentConfigLabel') }}
                </div>
                <button
                  type="button"
                  class="btn btn-sm"
                  @click="copyRotatedConfig"
                >
                  {{ rotateCopiedConfig ? t('host.copiedLabel') : t('host.copyConfigLabel') }}
                </button>
              </div>
              <pre class="bg-dark text-light p-2 rounded small mb-0">{{ rotatedAgentConfig }}</pre>
            </div>
          </div>
        </div>
      </form>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import apiClient from '../../api'
import { getApiErrorMessage } from '../../api/client'
import { parseTagsInput, formatTagsInput } from '../../utils/tags'
import { buildInstallCommand, buildAgentConfig } from '../../utils/agentInstall'
import { useConfirmDialog } from '../../composables/useConfirmDialog'
import { copyText } from '../../utils/copyText'

const uid = useId()

interface Host {
  name?: string
  hostname?: string
  ip_address?: string
  os?: string
  tags?: string[]
}

interface HostForm {
  name: string
  hostname: string
  ip_address: string
  os: string
  tags: string
}

interface RotateKeyResult {
  api_key: string
  [key: string]: unknown
}

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'updated', data: unknown): void
}>()

const props = withDefaults(defineProps<{
  hostId: string | number
  host?: Host | null
}>(), {
  host: null,
})

const { t } = useI18n()
const dialog = useConfirmDialog()
const saving = ref(false)
const editError = ref('')
const editForm = ref<HostForm>({ name: '', hostname: '', ip_address: '', os: '', tags: '' })
const rotateKeyLoading = ref(false)
const rotateKeyResult = ref<RotateKeyResult | null>(null)
const rotateCopiedKey = ref(false)
const rotateCopiedConfig = ref(false)
const rotateCopiedInstallCmd = ref(false)

const rotatedAgentConfig = computed(() => {
  if (!rotateKeyResult.value?.api_key) return ''
  return buildAgentConfig(rotateKeyResult.value.api_key)
})

const rotatedInstallCmd = computed(() => {
  if (!rotateKeyResult.value?.api_key) return ''
  return buildInstallCommand(rotateKeyResult.value.api_key)
})

watch(
  () => props.host,
  (host) => {
    editForm.value = {
      name: host?.name || '',
      hostname: host?.hostname || '',
      ip_address: host?.ip_address || '',
      os: host?.os || '',
      tags: formatTagsInput(host?.tags),
    }
  },
  { immediate: true }
)

async function saveEdit(): Promise<void> {
  editError.value = ''
  saving.value = true
  try {
    const res = await apiClient.updateHost(String(props.hostId), {
      name: editForm.value.name,
      hostname: editForm.value.hostname,
      ip_address: editForm.value.ip_address,
      os: editForm.value.os,
      tags: parseTagsInput(editForm.value.tags),
    })
    emit('updated', res.data)
    emit('close')
  } catch (e: unknown) {
    editError.value = getApiErrorMessage(e)
  } finally {
    saving.value = false
  }
}

async function rotateHostKey(): Promise<void> {
  const confirmed = await dialog.confirm({
    title: t('host.regenerateKeyDialogTitle'),
    message: t('host.regenerateKeyDialogMsg'),
    variant: 'warning',
  })
  if (!confirmed) return

  rotateKeyLoading.value = true
  rotateKeyResult.value = null
  try {
    const res = await apiClient.rotateHostKey(String(props.hostId))
    rotateKeyResult.value = res.data
  } catch (e: unknown) {
    console.error('Failed to rotate API key:', getApiErrorMessage(e))
  } finally {
    rotateKeyLoading.value = false
  }
}

async function copyRotatedKey(): Promise<void> {
  if (!rotateKeyResult.value?.api_key) return
  if (!await copyText(rotateKeyResult.value.api_key)) return
  rotateCopiedKey.value = true
  setTimeout(() => {
    rotateCopiedKey.value = false
  }, 1500)
}

async function copyRotatedConfig(): Promise<void> {
  if (!rotatedAgentConfig.value) return
  if (!await copyText(rotatedAgentConfig.value)) return
  rotateCopiedConfig.value = true
  setTimeout(() => {
    rotateCopiedConfig.value = false
  }, 1500)
}

async function copyRotatedInstallCmd(): Promise<void> {
  if (!rotatedInstallCmd.value) return
  if (!await copyText(rotatedInstallCmd.value)) return
  rotateCopiedInstallCmd.value = true
  setTimeout(() => {
    rotateCopiedInstallCmd.value = false
  }, 1500)
}
</script>
