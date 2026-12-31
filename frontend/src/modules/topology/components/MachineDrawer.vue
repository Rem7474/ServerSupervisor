<template>
  <aside
    tabindex="-1"
    :class="['offcanvas show', isNarrow ? 'offcanvas-bottom h-75' : 'offcanvas-end']"
    :aria-label="t('topology.detailsOf', { name: machine.name })"
    data-test="drawer"
  >
    <div class="offcanvas-header border-bottom gap-2">
      <div class="overflow-hidden">
        <h2 class="offcanvas-title text-truncate">
          {{ machine.name }}
        </h2>
        <MachineState
          :machine="machine"
          class="small"
        />
      </div>
      <button
        ref="closeButton"
        type="button"
        class="btn btn-icon btn-ghost-secondary ms-auto"
        :aria-label="t('common.close')"
        :title="t('common.close')"
        @click="emit('close')"
      >
        <IconX :size="16" />
      </button>
    </div>
    <div class="offcanvas-body">
      <dl class="row g-1 mb-3">
        <template
          v-for="fact in facts"
          :key="fact.label"
        >
          <dt class="col-5 text-secondary fw-normal">
            {{ fact.label }}
          </dt>
          <dd class="col-7 mb-0 text-break">
            {{ fact.value }}
          </dd>
        </template>
        <template v-if="machine.kind === 'host'">
          <dt class="col-5 text-secondary fw-normal">
            {{ t('topology.traffic') }}
          </dt>
          <dd class="col-7 mb-0">
            <TrafficRate :rate="traffic?.rate" />
          </dd>
          <template v-if="machine.lastSeen">
            <dt class="col-5 text-secondary fw-normal">
              {{ t('topology.lastSeen') }}
            </dt>
            <dd class="col-7 mb-0">
              <RelativeTime :date="machine.lastSeen" />
            </dd>
          </template>
        </template>
      </dl>
      <div class="d-flex flex-wrap gap-2 mb-4">
        <router-link
          v-if="machine.kind === 'host'"
          :to="`/hosts/${machine.refId}`"
          class="btn btn-sm"
        >
          {{ t('topology.openHost') }}
        </router-link>
        <router-link
          v-if="machine.kind === 'host'"
          :to="`/hosts/${machine.refId}?tab=exposition`"
          class="btn btn-sm"
        >
          {{ t('topology.openExposure') }}
        </router-link>
        <router-link
          v-if="machine.guest"
          :to="`/proxmox/guests/${machine.guest.id}`"
          class="btn btn-sm"
        >
          {{ t('topology.openGuest') }}
        </router-link>
      </div>

      <div class="d-flex align-items-center gap-2 mb-2">
        <h3 class="h4 flex-fill mb-0">
          {{ t('topology.routes') }}
        </h3>
        <button
          v-if="editable"
          type="button"
          class="btn btn-sm"
          data-test="add-port"
          @click="add()"
        >
          <IconPlus
            :size="14"
            class="icon"
          />{{ t('topology.addPort') }}
        </button>
      </div>
      <p
        v-if="!machine.routes.length"
        class="text-secondary"
      >
        {{ t('topology.noRouteHere') }}
      </p>
      <ul
        v-else
        class="list-group list-group-flush mb-4"
      >
        <li
          v-for="route in machine.routes"
          :key="route.id"
          class="list-group-item px-0"
        >
          <div class="d-flex align-items-center gap-2">
            <span class="fw-medium flex-fill text-break">{{ route.name || t('topology.portNumber', { port: route.port }) }}</span>
            <span class="font-monospace small">:{{ route.port }}</span>
            <button
              v-if="editable"
              type="button"
              class="btn btn-icon btn-sm btn-ghost-secondary flex-shrink-0"
              :aria-label="t('topology.editPort', { port: route.port })"
              :title="t('topology.editPort', { port: route.port })"
              @click="edit(route.port, route)"
            >
              <IconPencil :size="16" />
            </button>
          </div>
          <DomainLinks
            :domains="route.domains"
            :path="route.path"
          />
          <div class="mt-1">
            <RouteFlags
              :route="route"
              text
            />
          </div>
        </li>
      </ul>

      <template v-if="machine.ports.length">
        <h3 class="h4">
          {{ t('topology.ports') }}
        </h3>
        <ul class="list-group list-group-flush mb-4">
          <li
            v-for="port in machine.ports"
            :key="port.key"
            class="list-group-item px-0 d-flex align-items-center gap-2"
            :data-test="`port-${port.key}`"
          >
            <span class="font-monospace text-nowrap">{{ port.port }}/{{ port.protocol }}{{ port.inside.length ? ` → ${port.inside.join(', ')}` : '' }}</span>
            <span class="flex-fill text-break">{{ [port.name, port.containers.join(', ')].filter(Boolean).join(' · ') }}</span>
            <span class="small text-secondary text-end">{{ t(`topology.scope.${port.scope}`) }}{{ port.hidden ? ` · ${t('topology.hidden')}` : '' }}</span>
            <button
              v-if="editable"
              type="button"
              class="btn btn-icon btn-sm btn-ghost-secondary flex-shrink-0"
              :aria-label="t('topology.editPort', { port: port.port })"
              :title="t('topology.editPort', { port: port.port })"
              @click="edit(port.port)"
            >
              <IconPencil :size="16" />
            </button>
          </li>
        </ul>
      </template>

      <template v-if="machine.containers.length">
        <h3 class="h4">
          {{ t('topology.containers') }}
        </h3>
        <ul class="list-group list-group-flush mb-0">
          <li
            v-for="container in machine.containers"
            :key="container.id"
            class="list-group-item px-0"
          >
            <div class="d-flex gap-2">
              <span class="fw-medium flex-fill text-break">{{ container.name }}</span>
              <span :class="getEntityStateClass(container.state)">{{ getEntityStateLabel(container.state) }}</span>
            </div>
            <div class="small text-secondary text-break">
              {{ container.image }}{{ container.image_tag ? `:${container.image_tag}` : '' }}
            </div>
            <div
              v-if="container.net_rx_bytes || container.net_tx_bytes"
              class="small text-secondary"
            >
              {{ t('topology.containerTotals', { rx: formatBytes(container.net_rx_bytes), tx: formatBytes(container.net_tx_bytes) }) }}
            </div>
          </li>
        </ul>
      </template>
    </div>

    <RouteDialog
      v-if="editing"
      :title="editing.title"
      :value="editing.value"
      :is-port="editing.isPort"
      :served="editing.served"
      :removable="editing.removable"
      :error="error"
      :saving="editor.saving.value"
      @close="close()"
      @apply="apply"
      @remove="remove()"
    />
  </aside>
</template>

<script setup lang="ts">
import { useMediaQuery } from '../../../composables/useMediaQuery'
import { computed, onMounted, onUnmounted, ref, toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPencil, IconPlus, IconX } from '@tabler/icons-vue'
import RelativeTime from '../../../components/RelativeTime.vue'
import { useModalChrome } from '../../../composables/useModalChrome'
import { formatBytes } from '../../../utils/formatters'
import { getEntityStateClass, getEntityStateLabel } from '../../../utils/statusClasses'
import type { TopologyMachine, TrafficSample } from '../lib/topology'
import { useMachineEditing } from '../lib/useMachineEditing'
import type { MapEditor } from '../lib/useMapEditor'
import DomainLinks from './DomainLinks.vue'
import MachineState from './MachineState.vue'
import RouteDialog from './RouteDialog.vue'
import RouteFlags from './RouteFlags.vue'
import TrafficRate from './TrafficRate.vue'

const props = defineProps<{ machine: TopologyMachine; editor: MapEditor; traffic?: TrafficSample }>()
// Bottom sheet on a phone, side panel elsewhere.
const isNarrow = useMediaQuery('(max-width: 767.98px)')
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const { editing, error, edit, add, apply, remove, close, confirming } = useMachineEditing(toRef(props, 'machine'), props.editor)
const editable = computed(() => props.editor.quickEditable.value)

const facts = computed(() => {
  const { ips, guest, roles } = props.machine
  return [
    ips.length && { label: t('topology.addresses', ips.length), value: ips.join(', ') },
    guest && { label: t('topology.proxmox'), value: `${t(`topology.guestType.${guest.type === 'lxc' ? 'lxc' : 'vm'}`)} ${guest.vmid} · ${guest.node}` },
    roles.length && { label: t('topology.roleLabel'), value: roles.map((r) => t(`topology.role.${r}`)).join(', ') },
    props.machine.kind === 'guest' && { label: t('topology.agent'), value: t('topology.noAgent') },
  ].filter((f) => !!f)
})

// Not a modal: only a browser back goes through the shared stack.
useModalChrome(ref(null), true, { onClose: () => emit('close'), closeOnEsc: false, lockScroll: false, trapFocus: false })

// The page behind stays usable: Escape closes, and focus goes back where it was.
const closeButton = ref<HTMLButtonElement | null>(null)
let opener: Element | null = null
function onKeydown(event: KeyboardEvent): void {
  // A dialog on top of the panel takes the key for itself.
  if (event.key === 'Escape' && !event.defaultPrevented && !editing.value && !confirming.value) emit('close')
}
onMounted(() => {
  opener = document.activeElement
  closeButton.value?.focus({ preventScroll: true })
  document.addEventListener('keydown', onKeydown)
})
onUnmounted(() => {
  document.removeEventListener('keydown', onKeydown)
  if (opener instanceof HTMLElement && opener.isConnected) opener.focus({ preventScroll: true })
})
</script>
