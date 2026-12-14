import { computed, ref } from 'vue'
import apiClient from '../api'
import { getApiErrorMessage } from '../api/client'
import { useHostsStore } from '../stores/hosts'
import type {
  EndpointKind,
  NetworkFlowInput,
  NetworkFlowRule,
  NetworkPolicyCompliance,
  NetworkPolicyFinding,
  NetworkZone,
  NPMSyncResult,
} from '../types/netpolicy'

export interface IPOwner {
  name: string
  to: string
  source: 'host' | 'proxmox'
}

export type PolicyTab = 'zones' | 'flows' | 'compliance'

export function useNetworkPolicy() {
  const hostsStore = useHostsStore()

  const zones = ref<NetworkZone[]>([])
  const flows = ref<NetworkFlowRule[]>([])
  const compliance = ref<NetworkPolicyCompliance | null>(null)
  const lastNPMSync = ref<NPMSyncResult | null>(null)
  const loading = ref(false)
  const fetched = ref(false)
  const error = ref('')
  const busy = ref(false)
  // Proxmox guests by address: the inventory is a bonus for labelling, so a
  // failure leaves bare addresses rather than breaking the page.
  const guestByIP = ref(new Map<string, { id: string; name: string }>())

  const pendingFlows = computed(() => flows.value.filter((f) => f.status === 'pending'))
  const zoneByKey = computed(() => new Map(zones.value.map((z) => [z.key, z])))

  async function load(): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      const [policy, comp, npm] = await Promise.all([
        apiClient.getNetworkPolicy(),
        apiClient.getNetworkPolicyCompliance(),
        apiClient.getNetworkPolicyNPM(),
        hostsStore.fetchHosts(),
      ])
      await loadGuestNames()
      zones.value = policy.data.zones ?? []
      flows.value = policy.data.flows ?? []
      compliance.value = comp.data
      lastNPMSync.value = npm.data.last_sync
      fetched.value = true
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e)
    } finally {
      loading.value = false
    }
  }

  async function loadGuestNames(): Promise<void> {
    try {
      const inv = await apiClient.getIPInventory()
      const m = new Map<string, { id: string; name: string }>()
      for (const g of inv.data?.proxmox_guests ?? []) {
        for (const ip of g.ip_addresses ?? []) m.set(ip, { id: g.guest_id, name: g.name })
      }
      guestByIP.value = m
    } catch {
      guestByIP.value = new Map()
    }
  }

  // Runs a write, then reloads so the three panels never disagree.
  async function mutate(fn: () => Promise<unknown>): Promise<boolean> {
    busy.value = true
    error.value = ''
    try {
      await fn()
      await load()
      return true
    } catch (e: unknown) {
      error.value = getApiErrorMessage(e)
      return false
    } finally {
      busy.value = false
    }
  }

  const addMember = (zoneKey: string, kind: string, ref: string) =>
    mutate(() => apiClient.addNetworkZoneMember(zoneKey, kind, ref))
  const removeMember = (zoneKey: string, memberId: string) =>
    mutate(() => apiClient.removeNetworkZoneMember(zoneKey, memberId))
  const createFlow = (flow: NetworkFlowInput) => mutate(() => apiClient.createNetworkFlow(flow))
  const approveFlow = (id: string) => mutate(() => apiClient.approveNetworkFlow(id))
  const deleteFlow = (id: string) => mutate(() => apiClient.deleteNetworkFlow(id))
  const ackFinding = (f: NetworkPolicyFinding, reason: string) =>
    mutate(() => apiClient.ackNetworkPolicyFinding(f.code, f.subject, reason))
  const unackFinding = (f: NetworkPolicyFinding) =>
    mutate(() => apiClient.unackNetworkPolicyFinding(f.code, f.subject))
  const syncNPM = () => mutate(() => apiClient.syncNetworkPolicyNPM())

  // Human label of a flow endpoint: a zone's label, a host's name, else the raw reference.
  // Who owns an address: an agent host first, else a Proxmox guest.
  function ipOwner(ip: string): IPOwner | null {
    const host = hostsStore.hosts.find((h) => h.ip_address === ip)
    if (host) return { name: host.name, to: `/hosts/${host.id}`, source: 'host' }
    const guest = guestByIP.value.get(ip)
    if (guest) return { name: guest.name, to: `/proxmox/guests/${guest.id}`, source: 'proxmox' }
    return null
  }

  function endpointLabel(kind: EndpointKind, ref: string): string {
    if (kind === 'zone') return zoneByKey.value.get(ref)?.label ?? ref
    if (kind === 'host') return hostsStore.hosts.find((h) => h.id === ref)?.name ?? ref
    if (kind === 'ip') {
      const owner = ipOwner(ref)
      return owner ? `${ref} · ${owner.name}` : ref
    }
    return ref
  }

  return {
    zones, flows, compliance, lastNPMSync, loading, fetched, error, busy,
    pendingFlows, hosts: computed(() => hostsStore.hosts),
    load, addMember, removeMember, createFlow, approveFlow, deleteFlow, ackFinding, unackFinding, syncNPM,
    endpointLabel, ipOwner,
  }
}
