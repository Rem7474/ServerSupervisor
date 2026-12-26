<template>
  <fieldset :disabled="disabled">
    <legend class="h4">
      {{ t(`topology.entry.${kind}`) }}
    </legend>
    <div class="mb-3">
      <label
        class="form-label"
        :for="`${id}-label`"
      >{{ t('topology.fieldLabel') }}</label>
      <input
        :id="`${id}-label`"
        v-model="point.label"
        type="text"
        class="form-control"
        :placeholder="t(`topology.entry.${kind}`)"
        :data-test="`${kind}-label`"
      >
    </div>
    <div
      v-if="hosts"
      class="mb-3"
    >
      <label
        class="form-label"
        :for="`${id}-host`"
      >{{ t('topology.fieldMachine') }}</label>
      <select
        :id="`${id}-host`"
        :value="point.hostId"
        class="form-select"
        @change="setHost(($event.target as HTMLSelectElement).value)"
      >
        <option value="">
          {{ t('topology.notSupervised') }}
        </option>
        <option
          v-for="host in hosts"
          :key="host.refId"
          :value="host.refId"
        >
          {{ host.name }}
        </option>
        <option
          v-if="point.hostId && !machine"
          :value="point.hostId"
        >
          {{ t('topology.machineGone') }}
        </option>
      </select>
    </div>
    <div v-if="point.hostId">
      <label
        class="form-label"
        :for="`${id}-port`"
      >{{ t('topology.fieldPort') }}</label>
      <select
        :id="`${id}-port`"
        v-model="point.portId"
        class="form-select"
      >
        <option value="">
          {{ t('topology.wholeMachine') }}
        </option>
        <option
          v-for="port in ports"
          :key="port.key"
          :value="port.key"
        >
          {{ port.key.replace('-', '/') }}{{ port.containers.length ? ` · ${port.containers.join(', ')}` : '' }}
        </option>
      </select>
    </div>
    <div v-else>
      <label
        class="form-label"
        :for="`${id}-ip`"
      >{{ t('topology.fieldIp') }}</label>
      <input
        :id="`${id}-ip`"
        v-model="point.ip"
        type="text"
        class="form-control"
      >
    </div>
  </fieldset>
</template>

<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import type { EntryPoint } from '../lib/config'
import type { TopologyEntry, TopologyMachine } from '../lib/topology'

/** `hosts` is left out for the Internet, which no machine plays. */
const props = defineProps<{ kind: TopologyEntry['key']; hosts?: TopologyMachine[]; disabled: boolean }>()
const point = defineModel<Partial<EntryPoint>>({ required: true })
const { t } = useI18n()
const id = useId()

const machine = computed(() => props.hosts?.find((h) => h.refId === point.value.hostId))
// The port chosen earlier stays listed when its container is stopped or gone.
const ports = computed(() => {
  const list = (machine.value?.ports ?? []).filter((p) => p.scope !== 'internal').map(({ key, containers }) => ({ key, containers }))
  const chosen = point.value.portId
  return chosen && !list.some((p) => p.key === chosen) ? [...list, { key: chosen, containers: [] }] : list
})
function setHost(hostId: string): void {
  point.value.hostId = hostId
  point.value.portId = ''
}
</script>
