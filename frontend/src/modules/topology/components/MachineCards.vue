<template>
  <EmptyState
    v-if="!machines.length"
    :title="t('topology.noMatch')"
    :subtitle="t('topology.noMatchHint')"
    :icon="IconTopologyStar3"
  />
  <div
    v-else
    class="row row-cards"
  >
    <div
      v-for="machine in machines"
      :key="machine.id"
      class="col-md-6 col-xl-4"
    >
      <article
        class="card h-100"
        :class="{ 'border-primary': selectedId === machine.id }"
        :data-test="`card-${machine.name}`"
      >
        <div class="card-body d-flex flex-column gap-3">
          <div class="d-flex align-items-start gap-2">
            <div class="overflow-hidden flex-fill">
              <h3 class="h4 mb-1 text-truncate">
                {{ machine.name }}
              </h3>
              <div class="small text-secondary text-truncate">
                {{ [machine.ips[0], machine.guest && guestLabel(machine.guest)].filter(Boolean).join(' · ') || t('topology.noAddress') }}
              </div>
            </div>
            <span
              v-for="role in machine.roles"
              :key="role"
              class="badge"
              :class="role === 'proxy' ? 'bg-primary-lt text-primary' : 'bg-purple-lt text-purple'"
            >{{ t(`topology.role.${role}`) }}</span>
            <MachineState
              :machine="machine"
              class="small"
            />
          </div>

          <ul
            v-if="machine.routes.length"
            class="list-unstyled mb-0"
          >
            <li
              v-for="route in machine.routes.slice(0, MAX_ROUTES)"
              :key="route.id"
              class="d-flex align-items-center gap-2 topology-card-route"
            >
              <span class="text-truncate flex-fill">
                <DomainLinks
                  v-if="route.domains.length"
                  :domains="route.domains"
                  :path="route.path"
                />
                <template v-else>{{ route.name || t('topology.portNumber', { port: route.port }) }}</template>
              </span>
              <RouteFlags :route="route" />
              <span class="small font-monospace">:{{ route.port }}</span>
            </li>
            <li
              v-if="machine.routes.length > MAX_ROUTES"
              class="small text-secondary"
            >
              {{ t('topology.moreRoutes', { count: machine.routes.length - MAX_ROUTES }, machine.routes.length - MAX_ROUTES) }}
            </li>
          </ul>

          <div
            v-if="shownPorts(machine).length"
            class="d-flex flex-wrap gap-1"
          >
            <PortTag
              v-for="port in shownPorts(machine).slice(0, MAX_PORTS)"
              :key="port.key"
              :port="port"
            />
            <span
              v-if="shownPorts(machine).length > MAX_PORTS"
              class="small text-secondary"
            >+{{ shownPorts(machine).length - MAX_PORTS }}</span>
          </div>

          <div class="d-flex flex-wrap align-items-center gap-2 mt-auto small text-secondary">
            <span
              v-if="machine.kind === 'host'"
              class="flex-fill"
            >
              <span class="d-block">{{ t('topology.containersRunning', { running: running(machine), count: machine.containers.length }, machine.containers.length) }}</span>
              <TrafficRate :rate="traffic[machine.refId]?.rate" />
            </span>
            <span v-else>{{ t('topology.noAgent') }}</span>
            <button
              type="button"
              class="btn btn-sm ms-auto"
              :aria-expanded="selectedId === machine.id"
              :aria-label="t('topology.detailsOf', { name: machine.name })"
              @click="emit('select', machine.id)"
            >
              {{ t('topology.details') }}
            </button>
          </div>
        </div>
      </article>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconTopologyStar3 } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import type { TopologyMachine, TopologyPort, TrafficSample } from '../lib/topology'
import DomainLinks from './DomainLinks.vue'
import MachineState from './MachineState.vue'
import PortTag from './PortTag.vue'
import RouteFlags from './RouteFlags.vue'
import TrafficRate from './TrafficRate.vue'

defineProps<{ machines: TopologyMachine[]; traffic: Record<string, TrafficSample>; selectedId: string }>()
const emit = defineEmits<{ select: [id: string] }>()
const { t } = useI18n()

const MAX_ROUTES = 5
const MAX_PORTS = 8
const guestLabel = (g: NonNullable<TopologyMachine['guest']>): string => `${t(`topology.guestType.${g.type === 'lxc' ? 'lxc' : 'vm'}`)} ${g.vmid} · ${g.node}`
const running = (m: TopologyMachine): number => m.containers.filter((c) => c.state === 'running').length
const shownPorts = (m: TopologyMachine): TopologyPort[] => m.ports.filter((p) => !p.hidden)
</script>

<style scoped>
.topology-card-route { min-height: 2rem; }
</style>
