<template>
  <EmptyState
    v-if="!domains.length"
    :title="t(incomplete ? 'topology.domainsUnread' : 'topology.noDomain')"
    :subtitle="incomplete ? undefined : t('topology.noDomainHint')"
    :cta-label="!incomplete && npmSettings ? t('topology.npmSettings') : ''"
    :cta-to="npmSettings"
    :icon="IconWorldWww"
  />
  <div
    v-else
    class="card"
  >
    <div class="list-group list-group-flush">
      <div
        v-for="line in pagedLines"
        :key="line.id"
        class="list-group-item"
        :data-test="`domain-${line.domains[0]}`"
      >
        <div class="row g-2 align-items-center">
          <div class="col-md-5">
            <DomainLinks
              class="fw-medium"
              :domains="line.domains"
              :path="line.route?.path"
            />
          </div>
          <div class="col-md-4 d-flex align-items-center gap-2">
            <IconArrowRight
              :size="16"
              class="text-secondary flex-shrink-0"
              aria-hidden="true"
            />
            <span class="overflow-hidden">
              <button
                v-if="line.machine"
                type="button"
                class="btn btn-link px-0 py-1 min-w-0 text-decoration-none"
                @click="emit('select', line.machine.id)"
              >
                {{ line.machine.name }}
              </button>
              <span
                v-else
                class="text-break"
              >{{ line.target }}</span>
              <span class="font-monospace small">:{{ line.port }}</span>
              <span
                v-if="line.route?.name"
                class="d-block small text-secondary text-truncate"
              >{{ line.route.name }}</span>
            </span>
          </div>
          <div class="col-md-3 d-flex flex-wrap align-items-center gap-2 justify-content-md-end">
            <span
              v-if="!line.enabled"
              class="badge bg-secondary-lt text-secondary"
            >{{ t('topology.domainDisabled') }}</span>
            <span
              v-if="!line.machine"
              class="badge bg-warning-lt text-warning"
              :title="t('topology.unresolvedHint')"
            >{{ t('topology.unresolvedTag') }}</span>
            <RouteFlags
              v-if="line.route"
              :route="line.route"
            />
            <span
              v-for="source in line.sources"
              :key="source"
              class="badge badge-outline text-secondary fw-normal"
            >{{ t(`topology.source.${source}`) }}</span>
          </div>
        </div>
      </div>
    </div>
    <ListFooter
      v-bind="footer"
      @select="setPage"
      @more="nextPage"
    />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconArrowRight, IconWorldWww } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import ListFooter from '../../../shared/ui/ListFooter.vue'
import { usePagination } from '../../../composables/usePagination'
import type { TopologyDomain, TopologyMachine } from '../lib/topology'
import { npmSettingsAddress } from '../lib/npmSettings'
import DomainLinks from './DomainLinks.vue'
import RouteFlags from './RouteFlags.vue'

const props = defineProps<{
  domains: TopologyDomain[]
  machines: TopologyMachine[]
  /** Part of them was not read. */
  incomplete?: boolean
  /** Changes with the search: the list goes back to its start. */
  resetKey?: string
}>()
const emit = defineEmits<{ select: [id: string] }>()
const { t } = useI18n()

const npmSettings = computed(npmSettingsAddress)
const lines = computed(() => {
  const machines = new Map(props.machines.map((m) => [m.id, m]))
  return props.domains
    .map((d) => ({ ...d, machine: machines.get(d.machineId ?? '') }))
    // What asks for a look comes first; a proxy host turned off does not.
    .sort((a, b) => Number(!b.machine && b.enabled) - Number(!a.machine && a.enabled))
})
const { pagedItems: pagedLines, footer, setPage, nextPage } = usePagination({
  items: lines,
  pageSize: 25,
  allFromTablet: true,
  resetOn: [() => props.resetKey],
})
</script>
