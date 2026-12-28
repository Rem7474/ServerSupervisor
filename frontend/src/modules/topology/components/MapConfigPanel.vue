<template>
  <div data-test="map-config">
    <div
      v-if="failed"
      class="alert alert-warning d-flex flex-wrap align-items-center gap-2"
      role="alert"
    >
      <span class="flex-fill">{{ t('topology.configUnreadable') }}</span>
      <button
        type="button"
        class="btn btn-sm"
        @click="emit('retry')"
      >
        {{ t('common.retry') }}
      </button>
    </div>
    <div
      v-else-if="!can('network.layout')"
      class="alert alert-info"
    >
      {{ t('topology.readOnly') }}
    </div>
    <div
      v-if="draft.damaged"
      class="alert alert-warning"
      role="alert"
    >
      {{ t('topology.configDamaged') }}
    </div>

    <section class="card mb-3">
      <div class="card-header">
        <div>
          <h2 class="card-title">
            {{ t('topology.entryPoints') }}
          </h2>
          <p class="card-subtitle mb-0">
            {{ t('topology.entryPointsHint') }}
          </p>
        </div>
      </div>
      <div class="card-body">
        <div class="row g-4">
          <div class="col-md-4">
            <EntryPointFields
              v-model="draft.internet"
              kind="internet"
              :disabled="!editable"
            />
          </div>
          <div class="col-md-4">
            <EntryPointFields
              v-model="draft.proxy"
              kind="proxy"
              :machines="sorted"
              :detected="detected"
              :disabled="!editable"
            />
            <label class="form-check form-switch mt-3 mb-0">
              <input
                v-model="draft.proxyPublic"
                type="checkbox"
                class="form-check-input"
                :disabled="!editable"
                data-test="proxy-public"
              >
              <span class="form-check-label">{{ t('topology.proxyPublic') }}</span>
              <span class="form-check-description">{{ t('topology.proxyPublicHint') }}</span>
            </label>
          </div>
          <div class="col-md-4">
            <EntryPointFields
              v-model="draft.auth"
              kind="auth"
              :machines="sorted"
              :disabled="!editable"
            />
          </div>
        </div>
      </div>
    </section>

    <section
      v-if="orphans.length"
      class="card mb-3"
    >
      <div class="card-header">
        <div>
          <h2 class="card-title">
            {{ t('topology.orphans') }}
          </h2>
          <p class="card-subtitle mb-0">
            {{ t('topology.orphansHint') }}
          </p>
        </div>
      </div>
      <div class="list-group list-group-flush">
        <div
          v-for="service in orphans"
          :key="service.id"
          class="list-group-item d-flex align-items-center gap-3"
          :data-test="`orphan-${service.name}`"
        >
          <span class="flex-fill text-truncate">{{ service.name }} :{{ service.internalPort ?? '?' }}</span>
          <button
            v-if="editable"
            type="button"
            class="btn btn-icon btn-ghost-danger flex-shrink-0"
            :aria-label="t('topology.removeNamed', { name: service.name })"
            :title="t('topology.removeNamed', { name: service.name })"
            @click="remove(service)"
          >
            <IconTrash :size="16" />
          </button>
        </div>
      </div>
    </section>

    <div
      v-if="dirty || error || saved"
      class="card topology-save-bar"
      data-test="save-bar"
    >
      <div class="card-body d-flex flex-wrap align-items-center gap-2 py-2">
        <span
          class="flex-fill"
          :class="{ 'text-danger': error }"
          role="status"
        >{{ error || (dirty ? t('topology.unsaved') : t('topology.saved')) }}</span>
        <template v-if="dirty">
          <button
            v-if="conflict"
            type="button"
            class="btn"
            @click="editor.takeStored()"
          >
            {{ t('topology.takeStored') }}
          </button>
          <button
            v-else
            type="button"
            class="btn"
            :disabled="saving"
            @click="editor.reset()"
          >
            {{ t('topology.discard') }}
          </button>
          <button
            v-if="!conflict"
            type="button"
            class="btn btn-primary"
            :disabled="saving"
            data-test="save"
            @click="editor.save()"
          >
            <span
              v-if="saving"
              class="spinner-border spinner-border-sm me-2"
              aria-hidden="true"
            />{{ t('common.save') }}
          </button>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconTrash } from '@tabler/icons-vue'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { can } from '../../../shared/auth'
import { dropService, type ManualService } from '../lib/config'
import type { TopologyMachine } from '../lib/topology'
import type { MapEditor } from '../lib/useMapEditor'
import EntryPointFields from './EntryPointFields.vue'

const props = defineProps<{ editor: MapEditor; machines: TopologyMachine[]; failed: boolean; detected?: TopologyMachine; /** Machines not all read yet. */ incomplete?: boolean }>()
const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()
const dialog = useConfirmDialog()
const { draft, dirty, editable, error, conflict, saved, saving } = props.editor

const sorted = computed(() => [...props.machines].sort((a, b) => a.name.localeCompare(b.name)))
/** Ports added by hand on a machine that is gone: nothing else shows them. */
const orphans = computed(() => (props.incomplete ? [] : draft.value.services.filter((s) => !props.machines.some((m) => m.settingKeys.includes(s.hostId)))))

async function remove(service: ManualService): Promise<void> {
  const ok = await dialog.confirm({
    title: t('topology.removeNamed', { name: service.name }), message: t('topology.removeConfirm', { name: service.name }), variant: 'danger', okLabel: t('common.delete'),
  })
  if (ok) dropService(draft.value, service.id)
}
</script>

<style scoped>
.topology-save-bar {
  position: sticky;
  bottom: 0.75rem;
  z-index: var(--z-index-sticky);
  box-shadow: var(--ss-shadow-floating);
}
</style>
