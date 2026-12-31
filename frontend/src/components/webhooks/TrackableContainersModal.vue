<template>
  <div
    v-if="visible"
    ref="modalRef"
    class="modal modal-blur show d-block"
    style="background: var(--ss-panel-medium)"
    role="dialog"
    aria-modal="true"
  >
    <div class="modal-dialog modal-lg modal-dialog-scrollable modal-fullscreen-sm-down">
      <div class="modal-content">
        <div class="modal-header">
          <h5 class="modal-title">
            {{ t('webhooks.enableAutoUpdateTitle') }}
          </h5>
          <button
            type="button"
            :aria-label="t('common.close')"
            class="btn-close"
            @click="close"
          />
        </div>
        <div class="modal-body">
          <div
            v-if="errorMessage"
            class="alert alert-danger"
          >
            {{ errorMessage }}
          </div>

          <p class="text-muted small">
            {{ t('webhooks.autoUpdateExplanation') }}
          </p>

          <LoadingSkeleton
            v-if="loading"
            variant="list"
          />

          <EmptyState
            v-else-if="!containers.length"
            :title="t('webhooks.noContainersToTrackTitle')"
            :subtitle="t('webhooks.noContainersToTrackSubtitle')"
          />

          <template v-else>
            <!-- Global options applied to all created trackers -->
            <div class="card mb-3">
              <div class="card-body py-2">
                <div class="row g-2 align-items-end">
                  <div class="col-md-4">
                    <label
                      :for="`${uid}-1`"
                      class="form-label mb-1"
                    >{{ t('webhooks.healthcheckSecondsLabel') }}</label>
                    <input
                      :id="`${uid}-1`"
                      v-model.number="options.healthcheck_timeout_sec"
                      type="number"
                      min="0"
                      max="3600"
                      class="form-control form-control-sm"
                    >
                  </div>
                  <div class="col-md-8">
                    <div class="d-flex flex-wrap gap-3">
                      <label class="form-check mb-0">
                        <input
                          v-model="options.rollback_on_failure"
                          class="form-check-input"
                          type="checkbox"
                        >
                        <span class="form-check-label">{{ t('webhooks.rollbackOnFailureLabel') }}</span>
                      </label>
                      <label class="form-check mb-0">
                        <input
                          v-model="options.cleanup_after_update"
                          class="form-check-input"
                          type="checkbox"
                        >
                        <span class="form-check-label">{{ t('webhooks.cleanupOrphanImagesLabel') }}</span>
                      </label>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            <div class="table-responsive containers-scroll">
              <table class="table table-sm table-vcenter">
                <thead>
                  <tr>
                    <th style="width:32px">
                      <input
                        class="form-check-input m-0"
                        type="checkbox"
                        :checked="allSelected"
                        :indeterminate="someSelected"
                        @change="toggleAll"
                      >
                    </th>
                    <th>{{ t('webhooks.hostColumn') }}</th>
                    <th>Image</th>
                    <th>{{ t('webhooks.projectServiceColumn') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="(c, idx) in containers"
                    :key="rowKey(c)"
                  >
                    <td>
                      <input
                        v-model="selected"
                        class="form-check-input m-0"
                        type="checkbox"
                        :value="idx"
                      >
                    </td>
                    <td class="text-truncate">
                      {{ c.host_name || c.host_id }}
                    </td>
                    <td>
                      <code class="small">{{ c.image }}:{{ c.image_tag || 'latest' }}</code>
                    </td>
                    <td>
                      <code class="small">{{ c.compose_project }}{{ c.compose_service ? ' / ' + c.compose_service : '' }}</code>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>

            <div
              v-if="resultSummary"
              class="alert alert-info mt-2 mb-0"
            >
              {{ resultSummary }}
            </div>
          </template>
        </div>
        <div class="modal-footer">
          <button
            type="button"
            class="btn"
            @click="close"
          >
            {{ t('common.close') }}
          </button>
          <button
            type="button"
            class="btn btn-primary"
            :disabled="saving || !selected.length"
            @click="submit"
          >
            {{ saving ? t('webhooks.creatingLabel') : t('webhooks.createTrackersButton', { count: selected.length }, selected.length) }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import api from '../../api'
import { useModalChrome } from '../../composables/useModalChrome'
import LoadingSkeleton from '../LoadingSkeleton.vue'
import EmptyState from '../EmptyState.vue'

const uid = useId()

const { t } = useI18n()

interface Container {
  host_id: string
  host_name?: string
  image: string
  image_tag?: string
  compose_project: string
  compose_service?: string
}

interface BulkResult {
  created?: boolean
  name?: string
}

const props = withDefaults(defineProps<{
  visible?: boolean
}>(), {
  visible: false,
})

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'created'): void
}>()

const modalRef = ref<HTMLElement | null>(null)
useModalChrome(modalRef, () => props.visible, { onClose: close })

const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const resultSummary = ref('')
const containers = ref<Container[]>([])
const selected = ref<number[]>([])
const options = ref({
  healthcheck_timeout_sec: 0,
  rollback_on_failure: false,
  cleanup_after_update: false,
})

const allSelected = computed(() => containers.value.length > 0 && selected.value.length === containers.value.length)
const someSelected = computed(() => selected.value.length > 0 && selected.value.length < containers.value.length)

function rowKey(c: Container): string {
  return `${c.host_id}|${c.image}|${c.image_tag}|${c.compose_project}|${c.compose_service}`
}

watch(
  () => props.visible,
  async (visible) => {
    if (!visible) return
    await loadContainers()
  },
  { immediate: true }
)

async function loadContainers(): Promise<void> {
  loading.value = true
  errorMessage.value = ''
  resultSummary.value = ''
  selected.value = []
  try {
    const response = await api.getTrackableContainers()
    containers.value = Array.isArray(response.data?.containers) ? response.data.containers : []
    selected.value = containers.value.map((_, idx) => idx)
  } catch {
    errorMessage.value = t('webhooks.couldNotLoadContainersError')
    containers.value = []
  } finally {
    loading.value = false
  }
}

function toggleAll(): void {
  selected.value = allSelected.value ? [] : containers.value.map((_, idx) => idx)
}

async function submit(): Promise<void> {
  if (!selected.value.length) return
  saving.value = true
  errorMessage.value = ''
  resultSummary.value = ''
  const trackers = selected.value.map((idx) => {
    const c = containers.value[idx]
    const name = c.compose_service
      ? `${c.compose_project}/${c.compose_service}`
      : c.compose_project
    return {
      name,
      tracker_type: 'docker',
      docker_image: c.image,
      docker_tag: c.image_tag || 'latest',
      host_id: c.host_id,
      update_action: 'compose',
      compose_project: c.compose_project,
      compose_service: c.compose_service || '',
      healthcheck_timeout_sec: options.value.healthcheck_timeout_sec || 0,
      rollback_on_failure: options.value.rollback_on_failure,
      cleanup_after_update: options.value.cleanup_after_update,
      notify_channels: [],
      notify_on_release: false,
      enabled: true,
    }
  })
  try {
    const response = await api.createReleaseTrackersBulk(trackers)
    const created = response.data?.created ?? 0
    const failed = ((response.data?.results || []) as BulkResult[]).filter((r) => !r.created)
    emit('created')
    if (failed.length) {
      const summary = t('webhooks.trackersCreatedSummary', {
        created: t('webhooks.trackersCreatedCount', { count: created }, created),
        failed: t('webhooks.trackersFailedCount', { count: failed.length }, failed.length),
        names: failed.map((r) => r.name || '?').join(', ') })
      // loadContainers() resets resultSummary: set it once the list is reloaded.
      await loadContainers()
      resultSummary.value = summary
    } else {
      close()
    }
  } catch {
    errorMessage.value = t('webhooks.bulkCreationFailedError')
  } finally {
    saving.value = false
  }
}

function close(): void {
  emit('close')
}
</script>

<style scoped>
/* The scroll container here is .modal-body (via .modal-dialog-scrollable),
   not this table — so pin the header to that ancestor's scroll instead of
   giving the table its own nested max-height/overflow. */
.containers-scroll thead th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--tblr-bg-surface);
}
</style>
