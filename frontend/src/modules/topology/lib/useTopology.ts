import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getApiErrorMessage } from '../../../api/client'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import { useIPInventory, useMapConfig, useSnapshot, useTopologyFeed } from '../queries'
import { parseConfig } from './config'
import { MACHINE_FILTERS, buildTopology, filterMachines, machineState, nextTraffic, type MachineFilter, type TrafficSample } from './topology'

/** The map of the network: what is read, what is shown of it, and what is selected. */
export function useTopology() {
  const { t } = useI18n()
  const snapshot = useSnapshot()
  const stored = useMapConfig()
  const inventory = useIPInventory()
  const feed = useTopologyFeed()

  const topology = computed(() => buildTopology({
    hosts: snapshot.data.value?.hosts ?? [],
    containers: snapshot.data.value?.containers ?? [],
    inventory: inventory.data.value,
    config: parseConfig(stored.data.value),
  }))

  const traffic = shallowRef<Record<string, TrafficSample>>({})
  watch(() => snapshot.data.value?.hosts, (hosts) => { if (hosts) traffic.value = nextTraffic(traffic.value, hosts) }, { immediate: true })

  const search = useQueryParam<string>('q', '')
  const filter = useQueryParam<MachineFilter>('show', '', MACHINE_FILTERS)
  const node = useQueryParam<string>('node', '')
  const visibleMachines = computed(() => filterMachines(topology.value.machines, search.value, filter.value))
  const selected = computed(() => topology.value.machines.find((m) => m.id === node.value))
  const visibleDomains = computed(() => {
    const words = search.value.toLowerCase().split(/\s+/).filter(Boolean)
    const names = new Map(topology.value.machines.map((m) => [m.id, m.name]))
    return topology.value.domains.filter((d) => {
      const text = [...d.domains, d.target, `:${d.port}`, names.get(d.machineId ?? '') ?? '', d.route?.name].join('\n').toLowerCase()
      return words.every((w) => text.includes(w))
    })
  })

  const counts = computed(() => {
    const { machines, domains } = topology.value
    const active = domains.filter((d) => d.enabled)
    return {
      machines: machines.length,
      up: machines.filter((m) => machineState(m) === 'ok').length,
      domains: active.reduce((n, d) => n + d.domains.length, 0),
      unresolved: active.filter((d) => !d.machineId).length,
      publishedPorts: machines.reduce((n, m) => n + m.ports.filter((p) => p.scope === 'published').length, 0),
      direct: machines.reduce((n, m) => n + m.routes.filter((r) => r.internet && !r.proxy).length, 0),
    }
  })
  /** Null until two measures of a host were seen. */
  const totalRate = computed(() => {
    const rates = Object.values(traffic.value).flatMap((s) => s.rate ?? [])
    return rates.length ? { rx: rates.reduce((n, r) => n + r.rx, 0), tx: rates.reduce((n, r) => n + r.tx, 0) } : null
  })

  return {
    topology, traffic, totalRate, counts, visibleMachines, visibleDomains, search, filter, node, selected,
    loading: snapshot.isPending,
    error: computed(() => (snapshot.error.value ? getApiErrorMessage(snapshot.error.value, t('topology.loadError')) : '')),
    // Without them the map is incomplete, and it must say so.
    inventoryLoading: inventory.isPending,
    inventoryFailed: inventory.isError,
    configLoading: stored.isPending,
    // Never read; a later failure leaves the last version on screen.
    configFailed: stored.isLoadingError,
    storedConfig: stored.data,
    reload: () => { void Promise.all([snapshot.refetch(), stored.refetch(), inventory.refetch()]) },
    reloadConfig: stored.refetch,
    feed,
  }
}
