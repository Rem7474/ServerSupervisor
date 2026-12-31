<template>
  <div>
    <EmptyState
      v-if="!machines.length"
      :title="t('topology.noMatch')"
      :subtitle="t('topology.noMatchHint')"
      :icon="IconTopologyStar3"
    />
    <template v-else>
      <button
        v-if="routed.length"
        type="button"
        class="btn btn-link px-0 mb-2 d-sm-none"
        :aria-expanded="legendShown"
        data-test="legend-toggle"
        @click="legendShown = !legendShown"
      >
        {{ t('topology.legend') }}
        <component
          :is="legendShown ? IconChevronUp : IconChevronDown"
          :size="16"
          class="ms-1"
          aria-hidden="true"
        />
      </button>
      <ul
        v-if="routed.length"
        class="list-inline small text-secondary mb-3"
        :class="{ 'd-none d-sm-block': !legendShown }"
        :aria-label="t('topology.legend')"
      >
        <li
          v-for="entry in entries"
          :key="entry.key"
          class="list-inline-item"
        >
          <span
            class="topology-swatch"
            :class="`lane-${entry.key}`"
          />{{ t(`topology.lane.${entry.key}`) }}
        </li>
      </ul>
      <EmptyState
        v-else-if="!incomplete"
        :title="t('topology.noRoute')"
        :subtitle="t('topology.noRouteHint')"
        :cta-label="npmSettings ? t('topology.npmSettings') : ''"
        :cta-to="npmSettings"
        :icon="IconTopologyStar3"
      />

      <div
        ref="canvas"
        class="position-relative"
        :style="{ height: `${layout.height}px` }"
        data-test="canvas"
      >
        <svg
          class="topology-edges position-absolute inset-0 pe-none"
          :class="{ dimmed: highlighted.size }"
          width="100%"
          :height="layout.height"
          aria-hidden="true"
        >
          <g class="base">
            <path
              v-for="link in layout.links"
              :key="link.id"
              :d="link.path"
              :class="link.id === 'internet-proxy' ? 'lane-internet' : 'lane-auth'"
            />
            <path
              v-for="route in layout.routes"
              :key="route.id"
              :d="route.path"
              :class="`lane-${route.lane}`"
              :data-route="route.id"
            />
          </g>
          <g class="active">
            <path
              v-for="link in activeLinks"
              :key="link.id"
              :d="link.path"
              :class="link.id === 'internet-proxy' ? 'lane-internet' : 'lane-auth'"
            />
            <path
              v-for="route in activeRoutes"
              :key="route.id"
              :d="route.path"
              :class="`lane-${route.lane}`"
            />
          </g>
          <circle
            v-for="route in layout.routes"
            :key="route.id"
            :cx="route.end.x"
            :cy="route.end.y"
            r="4"
            :class="`lane-${route.lane}`"
          />
        </svg>

        <component
          :is="entry.machineId ? 'button' : 'div'"
          v-for="entry in entries"
          :key="entry.key"
          :type="entry.machineId ? 'button' : undefined"
          class="topology-entry card position-absolute flex-row align-items-center gap-2 px-2 py-2 text-start text-reset"
          :class="[`lane-${entry.key}`, { 'card-link': entry.machineId }]"
          :style="place(layout.entries[entry.key])"
          :data-test="`entry-${entry.key}`"
          @click="entry.machineId && emit('select', entry.machineId)"
        >
          <component
            :is="ENTRY_ICONS[entry.key]"
            :size="24"
            class="d-none d-sm-block flex-shrink-0"
            aria-hidden="true"
          />
          <span class="overflow-hidden">
            <span class="text-truncate-2 fw-medium lh-sm">{{ entry.label || t(`topology.entry.${entry.key}`) }}</span>
            <span
              v-if="entry.detail"
              class="d-block text-truncate small text-secondary"
            >{{ entry.detail }}</span>
          </span>
        </component>

        <section
          v-for="card in cards"
          :key="card.machine.id"
          class="card position-absolute overflow-hidden list-group list-group-flush rounded-3"
          :class="{ 'border-primary': selectedId === card.machine.id }"
          :style="place(layout.cards[card.machine.id])"
          :aria-label="card.machine.name"
          :data-test="`node-${card.machine.name}`"
          @mouseenter="hover = { machineId: card.machine.id }"
          @mouseleave="hover = null"
        >
          <button
            type="button"
            class="topology-node-header list-group-item list-group-item-action d-flex align-items-center gap-2 px-3 py-0"
            :aria-expanded="selectedId === card.machine.id"
            @click="emit('select', card.machine.id)"
            @focus="hover = { machineId: card.machine.id }"
            @blur="hover = null"
          >
            <MachineState
              :machine="card.machine"
              dot-only
            />
            <span class="overflow-hidden flex-fill">
              <span class="d-block text-truncate fw-medium">{{ card.machine.name }}</span>
              <span class="d-block text-truncate small text-secondary">{{ subtitle(card.machine) }}</span>
            </span>
            <span
              v-for="role in card.machine.roles"
              :key="role"
              class="badge flex-shrink-0"
              :class="role === 'proxy' ? 'bg-primary-lt text-primary' : 'bg-purple-lt text-purple'"
            >{{ t(`topology.role.${role}`) }}</span>
          </button>
          <button
            v-for="row in card.rows"
            :key="row.key"
            type="button"
            class="topology-row lh-sm list-group-item list-group-item-action d-flex align-items-center gap-2 px-3 py-0"
            :class="{ active: row.route && highlighted.has(row.route.id) }"
            @click="emit('select', card.machine.id)"
            @mouseenter="hover = { machineId: card.machine.id, routeId: row.route?.id }"
            @mouseleave="hover = { machineId: card.machine.id }"
            @focus="hover = { machineId: card.machine.id, routeId: row.route?.id }"
            @blur="hover = null"
          >
            <span class="overflow-hidden flex-fill">
              <span class="d-block text-truncate">{{ row.title }}</span>
              <span class="d-block text-truncate small text-secondary">{{ row.detail }}</span>
            </span>
            <RouteFlags
              v-if="row.route"
              :route="row.route"
            />
            <span class="flex-shrink-0 font-monospace small">:{{ row.port }}</span>
          </button>
          <button
            v-if="card.others"
            type="button"
            class="topology-footer small text-secondary list-group-item list-group-item-action d-flex align-items-center gap-2 px-3 py-0"
            :aria-expanded="expanded.has(card.machine.id)"
            @click="toggle(card.machine.id)"
          >
            <component
              :is="expanded.has(card.machine.id) ? IconChevronUp : IconChevronDown"
              :size="14"
              aria-hidden="true"
            />
            {{ expanded.has(card.machine.id) ? t('topology.hidePorts') : t('topology.otherPorts', { count: card.others }, card.others) }}
          </button>
        </section>
      </div>

      <template v-if="unrouted.length">
        <h3 class="h4 mt-4 mb-2">
          {{ t(incomplete ? 'topology.unroutedYet' : 'topology.unrouted', { count: unrouted.length }, unrouted.length) }}
        </h3>
        <div class="row g-2">
          <div
            v-for="machine in unrouted"
            :key="machine.id"
            class="col-12 col-sm-6 col-lg-4 col-xxl-3"
          >
            <button
              type="button"
              class="card card-link flex-row align-items-center gap-2 h-100 w-100 px-3 py-2 text-start text-reset"
              :class="{ 'border-primary': selectedId === machine.id }"
              :data-test="`other-${machine.name}`"
              @click="emit('select', machine.id)"
            >
              <MachineState
                :machine="machine"
                dot-only
              />
              <span class="overflow-hidden flex-fill">
                <span class="d-block text-truncate">{{ machine.name }}</span>
                <span class="d-block text-truncate small text-secondary">{{ subtitle(machine) }}</span>
              </span>
              <span
                v-if="publishedCount(machine)"
                class="small text-secondary text-nowrap"
              >{{ t('topology.portCount', { count: publishedCount(machine) }, publishedCount(machine)) }}</span>
            </button>
          </div>
        </div>
      </template>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch, type CSSProperties } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconArrowsShuffle, IconChevronDown, IconChevronUp, IconLock, IconTopologyStar3, IconWorld } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import { layoutGraph, type Box } from '../lib/layout'
import { npmSettingsAddress } from '../lib/npmSettings'
import { laneOf, type TopologyEntry, type TopologyMachine } from '../lib/topology'
import MachineState from './MachineState.vue'
import RouteFlags from './RouteFlags.vue'

const props = defineProps<{ machines: TopologyMachine[]; entries: TopologyEntry[]; selectedId: string; /** Part of the routes was not read. */ incomplete?: boolean }>()
/** Phones only: the legend folds behind its name. */
const legendShown = ref(false)
const emit = defineEmits<{ select: [id: string] }>()
const { t } = useI18n()

const npmSettings = computed(npmSettingsAddress)
const ENTRY_ICONS = { internet: IconWorld, proxy: IconArrowsShuffle, auth: IconLock }

const routed = computed(() => props.machines.filter((m) => m.routes.length))
const unrouted = computed(() => props.machines.filter((m) => !m.routes.length))
const expanded = ref(new Set<string>())
function toggle(id: string): void {
  if (!expanded.value.delete(id)) expanded.value.add(id)
}

const cards = computed(() => routed.value.map((machine) => {
  const others = machine.ports.filter((p) => !p.route && !p.hidden)
  const rows = machine.routes.map((route) => {
    const containers = [...new Set(machine.ports.filter((p) => p.port === route.port).flatMap((p) => p.containers))].join(', ')
    const domains = route.domains.join(', ')
    const title = route.name || containers || domains || t('topology.portNumber', { port: route.port })
    return { key: route.id, route, port: route.port, title, detail: domains && title !== domains ? domains + (route.path === '/' ? '' : route.path) : containers || t('topology.scope.declared') }
  })
  const extra = expanded.value.has(machine.id)
    ? others.map((p) => ({ key: p.key, route: undefined, port: p.port, title: p.name || p.containers.join(', ') || t('topology.portNumber', { port: p.port }), detail: `${p.protocol} · ${t(`topology.scope.${p.scope}`)}` }))
    : []
  return { machine, rows: [...rows, ...extra], others: others.length }
}))

// The drawing follows the width of the page. A hidden tab measures 0: keep the last one.
const canvas = ref<HTMLElement | null>(null)
const width = ref(1080)
const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(([entry]) => {
  const next = Math.floor(entry!.contentRect.width)
  if (next) width.value = next
})
watch(canvas, (el, old) => {
  if (old) observer?.unobserve(old)
  if (!el) return
  observer?.observe(el)
  if (el.clientWidth) width.value = el.clientWidth
}, { flush: 'post' })
onBeforeUnmount(() => observer?.disconnect())

const layout = computed(() => layoutGraph(width.value, routed.value.length ? props.entries.map((e) => e.key) : [], cards.value.map((card) => ({
  id: card.machine.id,
  rows: card.rows.map((r) => (r.route ? { routeId: r.route.id, lane: laneOf(r.route), internet: r.route.internet } : {})),
  footer: card.others > 0,
}))))
const place = (box?: Box): CSSProperties => (box ? { left: `${box.x}px`, top: `${box.y}px`, width: `${box.width}px`, height: `${box.height}px` } : { display: 'none' })

const hover = ref<{ machineId: string; routeId?: string } | null>(null)
const highlighted = computed(() => {
  const machineId = hover.value?.machineId ?? props.selectedId
  const routeId = hover.value?.routeId
  return new Set(layout.value.routes.filter((r) => (routeId ? r.id === routeId : r.machineId === machineId)).map((r) => r.id))
})
const activeRoutes = computed(() => layout.value.routes.filter((r) => highlighted.value.has(r.id)))
const activeLinks = computed(() => layout.value.links.filter((link) => activeRoutes.value.some((r) => (
  link.id === 'proxy-auth' ? r.lane === 'auth' : r.internet && r.lane !== 'internet'
))))

const subtitle = (m: TopologyMachine): string => [m.ips[0], m.guest?.node].filter(Boolean).join(' · ') || t('topology.noAddress')
const publishedCount = (m: TopologyMachine): number => m.ports.filter((p) => p.scope === 'published' && !p.hidden).length
</script>

<style scoped>
/* The graph is drawn: each lane gives its colour to its edges, its entry and its legend mark. */
.lane-internet { --lane: var(--tblr-orange); }
.lane-proxy { --lane: var(--tblr-primary); }
.lane-auth { --lane: var(--tblr-purple); }

/* A legend mark drawn like an edge. */
.topology-swatch {
  display: inline-block;
  width: 1.25rem;
  height: 3px;
  margin-right: 0.375rem;
  vertical-align: middle;
  background: var(--lane);
}

/* SVG strokes of the edges; the highlighted ones are drawn over the dimmed rest. */
.topology-edges path {
  fill: none;
  stroke: var(--lane);
  stroke-width: 2;
}

.topology-edges circle { fill: var(--lane); }
.topology-edges .base { opacity: 0.7; transition: opacity 0.15s; }
.topology-edges.dimmed .base { opacity: 0.2; }
.topology-edges .active path { stroke-width: 3; }

/* An entry point carries the colour of its lane. */
.topology-entry { border-color: var(--lane); }
.topology-entry > svg { color: var(--lane); }

/* The edges end at these heights (lib/layout.ts). */
.topology-node-header { height: 51px; }
.topology-row { height: 46px; }
.topology-footer { height: 35px; }

@media (prefers-reduced-motion: reduce) {
  .topology-edges .base { transition: none; }
}
</style>
