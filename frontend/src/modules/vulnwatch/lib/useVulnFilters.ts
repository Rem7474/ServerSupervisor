import { computed, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import { compareStrings } from '../../../utils/formatters'
import type { Vulnerability } from '../../../types/generated'
import { filterItems, PRIORITIES, STATUS_FILTERS, type Priority, type StatusFilter } from './vulnwatch'

const unique = (values: string[]): string[] => [...new Set(values.filter(Boolean))].sort((a, b) => compareStrings(a, b))

/** The filters of the list, kept in the address. */
export function useVulnFilters(items: Readonly<Ref<Vulnerability[]>>) {
  const route = useRoute()
  const router = useRouter()
  const priority = useQueryParam<Priority | ''>('priority', '', PRIORITIES)
  const product = useQueryParam<string>('product', '')
  const machine = useQueryParam<string>('machine', '')
  const status = useQueryParam<StatusFilter>('status', 'active', STATUS_FILTERS)

  // The chosen value stays listed even when no line carries it any more.
  const products = computed(() => unique([...items.value.map((v) => v.product), product.value]))
  const machines = computed(() => unique(items.value.flatMap((v) => v.machines.map((m) => m.name))))
  const locations = computed(() => unique([
    ...items.value.map((v) => v.location),
    machines.value.includes(machine.value) ? '' : machine.value,
  ]))

  const count = computed(() =>
    [priority.value, product.value, machine.value, status.value !== 'active'].filter(Boolean).length)
  const visible = computed(() => filterItems(items.value, {
    priority: priority.value, product: product.value, machine: machine.value, status: status.value,
  }))

  function togglePriority(value: Priority): void {
    priority.value = priority.value === value ? '' : value
  }

  // One navigation: four writes in a row would each start from the same address.
  function clear(): void {
    void router.replace({
      query: { ...route.query, priority: undefined, product: undefined, machine: undefined, status: undefined },
    })
  }

  return { priority, product, machine, status, products, machines, locations, count, visible, togglePriority, clear }
}
