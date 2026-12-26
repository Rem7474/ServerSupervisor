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
              :hosts="hosts"
              :disabled="!editable"
            />
          </div>
          <div class="col-md-4">
            <EntryPointFields
              v-model="draft.auth"
              kind="auth"
              :hosts="hosts"
              :disabled="!editable"
            />
          </div>
        </div>
      </div>
    </section>

    <section class="card mb-3">
      <div class="card-header flex-wrap gap-2">
        <div class="flex-fill">
          <h2 class="card-title">
            {{ t('topology.detectedPorts') }}
          </h2>
          <p class="card-subtitle mb-0">
            {{ t('topology.detectedPortsHint') }}
          </p>
        </div>
        <select
          v-model="hostId"
          class="form-select w-auto mw-100"
          :aria-label="t('topology.fieldMachine')"
          data-test="config-host"
        >
          <option
            v-for="host in hosts"
            :key="host.refId"
            :value="host.refId"
          >
            {{ host.name }}
          </option>
        </select>
      </div>
      <EmptyState
        v-if="!portLines.length"
        :title="t('topology.noPort')"
        :subtitle="t('topology.noPortHint')"
        :icon="IconPlugConnected"
      />
      <div
        v-else
        class="list-group list-group-flush"
      >
        <div
          v-for="line in portLines"
          :key="line.port"
          class="list-group-item d-flex align-items-center gap-3"
          :data-test="`config-port-${line.port}`"
        >
          <span
            class="font-monospace flex-shrink-0 topology-config-port"
          >{{ line.port }}</span>
          <span class="flex-fill overflow-hidden">
            <span class="d-block text-truncate">{{ line.setting.name || line.containers || t('topology.portNumber', { port: line.port }) }}</span>
            <span class="d-block text-truncate small text-secondary">{{ describe(line.setting, line.setting.name ? line.containers : '') || t('topology.asDetected') }}</span>
          </span>
          <button
            v-if="editable"
            type="button"
            class="btn btn-icon btn-ghost-secondary flex-shrink-0"
            :aria-label="t('topology.editPort', { port: line.port })"
            :title="t('topology.editPort', { port: line.port })"
            @click="editPort(line.port, line.setting)"
          >
            <IconPencil :size="16" />
          </button>
        </div>
      </div>
    </section>

    <section class="card mb-3">
      <div class="card-header flex-wrap gap-2">
        <div class="flex-fill">
          <h2 class="card-title">
            {{ t('topology.manualServices') }}
          </h2>
          <p class="card-subtitle mb-0">
            {{ t('topology.manualServicesHint') }}
          </p>
        </div>
        <button
          v-if="editable"
          type="button"
          class="btn"
          @click="editing = { title: t('topology.addService'), isPort: false, value: { ...newService(hostId), enabled: true } }"
        >
          <IconPlus
            :size="16"
            class="icon"
          />{{ t('topology.addService') }}
        </button>
      </div>
      <EmptyState
        v-if="!draft.services.length"
        :title="t('topology.noService')"
        :subtitle="t('topology.noServiceHint')"
        :icon="IconServer"
      />
      <div
        v-else
        class="list-group list-group-flush"
      >
        <div
          v-for="service in draft.services"
          :key="service.id"
          class="list-group-item d-flex align-items-center gap-3"
          :data-test="`config-service-${service.name}`"
        >
          <span class="flex-fill overflow-hidden">
            <span class="d-block text-truncate">{{ service.name }}</span>
            <span class="d-block text-truncate small text-secondary">{{ describe({ ...service, enabled: true }, `${hostName(service.hostId)}:${service.internalPort ?? '?'}`) }}</span>
          </span>
          <template v-if="editable">
            <button
              type="button"
              class="btn btn-icon btn-ghost-secondary flex-shrink-0"
              :aria-label="t('topology.editNamed', { name: service.name })"
              :title="t('topology.editNamed', { name: service.name })"
              @click="editing = { title: t('topology.editNamed', { name: service.name }), isPort: false, value: { ...service, enabled: true } }"
            >
              <IconPencil :size="16" />
            </button>
            <button
              type="button"
              class="btn btn-icon btn-ghost-danger flex-shrink-0"
              :aria-label="t('topology.removeNamed', { name: service.name })"
              :title="t('topology.removeNamed', { name: service.name })"
              @click="remove(service)"
            >
              <IconTrash :size="16" />
            </button>
          </template>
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

    <RouteDialog
      v-if="editing"
      :title="editing.title"
      :value="editing.value"
      :is-port="editing.isPort"
      :hosts="hosts"
      @close="editing = null"
      @apply="apply"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPencil, IconPlugConnected, IconPlus, IconServer, IconTrash } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { can } from '../../../shared/auth'
import { newService, type ManualService, type PortSetting } from '../lib/config'
import type { TopologyMachine } from '../lib/topology'
import type { MapEditor } from '../lib/useMapEditor'
import EntryPointFields from './EntryPointFields.vue'
import RouteDialog from './RouteDialog.vue'

const props = defineProps<{ editor: MapEditor; machines: TopologyMachine[]; failed: boolean }>()
const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()
const dialog = useConfirmDialog()
const { draft, dirty, editable, error, conflict, saved, saving } = props.editor

const hosts = computed(() => props.machines.filter((m) => m.kind === 'host').sort((a, b) => a.name.localeCompare(b.name)))
const hostName = (id: string): string => hosts.value.find((h) => h.refId === id)?.name ?? t('topology.machineGone')

// One machine at a time: the first one with ports until another is chosen.
const chosen = ref('')
const hostId = computed({
  get: () => (hosts.value.some((h) => h.refId === chosen.value) ? chosen.value : (hosts.value.find((h) => h.ports.length) ?? hosts.value[0])?.refId ?? ''),
  set: (id) => { chosen.value = id },
})

/** The ports seen on the machine, and those that only a setting remembers. */
const portLines = computed(() => {
  const containers = new Map<number, Set<string>>()
  for (const p of hosts.value.find((h) => h.refId === hostId.value)?.ports ?? []) {
    if (p.scope === 'declared') continue
    containers.set(p.port, new Set([...(containers.get(p.port) ?? []), ...p.containers]))
  }
  for (const port of Object.keys(draft.value.ports[hostId.value] ?? {})) {
    if (!containers.has(Number(port)) && Number(port)) containers.set(Number(port), new Set())
  }
  return [...containers].sort(([a], [b]) => a - b)
    .map(([port, names]) => ({ port, containers: [...names].join(', '), setting: props.editor.portSetting(hostId.value, port) }))
})
function describe(s: PortSetting, target: string): string {
  return [
    target, s.domain, !s.enabled && t('topology.hidden'), s.linkToProxy && t('topology.flagProxy'), s.linkToAuthelia && t('topology.flagAuth'),
    s.exposedToInternet && [t('topology.entry.internet'), s.externalPort && `:${s.externalPort}`].filter(Boolean).join(' '),
  ].filter(Boolean).join(' · ')
}

type RouteForm = ManualService & { enabled: boolean }
const editing = ref<{ title: string; isPort: boolean; value: RouteForm } | null>(null)
function editPort(port: number, setting: PortSetting): void {
  editing.value = { title: t('topology.editPort', { port }), isPort: true, value: { id: '', tags: '', hostId: hostId.value, internalPort: port, ...setting } }
}
function apply(value: RouteForm): void {
  const { enabled, ...service } = value
  if (editing.value?.isPort) {
    const { id: _id, tags: _tags, hostId: host, internalPort, ...setting } = service
    props.editor.setPort(host, Number(internalPort), { ...setting, enabled })
  } else {
    props.editor.setService(service)
  }
  editing.value = null
}
async function remove(service: ManualService): Promise<void> {
  const ok = await dialog.confirm({
    title: t('topology.removeNamed', { name: service.name }), message: t('topology.removeConfirm', { name: service.name }), variant: 'danger', okLabel: t('common.delete'),
  })
  if (ok) props.editor.removeService(service.id)
}
</script>

<style scoped>
.topology-config-port { min-width: 3rem; }

.topology-save-bar {
  position: sticky;
  bottom: 0.75rem;
  z-index: var(--z-index-sticky);
  box-shadow: var(--ss-shadow-floating);
}
</style>
