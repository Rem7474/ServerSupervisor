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
      v-if="machines"
      class="mb-3"
    >
      <label
        class="form-label"
        :for="`${id}-host`"
      >{{ t('topology.fieldMachine') }}</label>
      <select
        :id="`${id}-host`"
        :value="machine?.settingKeys[0] ?? point.hostId"
        class="form-select"
        @change="setHost(($event.target as HTMLSelectElement).value)"
      >
        <option value="">
          {{ detected ? t('topology.detectedMachine', { name: detected.name }) : t('topology.notSupervised') }}
        </option>
        <option
          v-for="option in machines"
          :key="option.id"
          :value="option.settingKeys[0]"
        >
          {{ option.name }}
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
        autocapitalize="none"
        autocorrect="off"
        spellcheck="false"
        inputmode="url"
      >
    </div>
  </fieldset>
</template>

<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import type { EntryPoint } from '../lib/config'
import type { TopologyEntry, TopologyMachine } from '../lib/topology'

/** `machines` is left out for the Internet, which no machine plays. `detected` stands when none is chosen. */
const props = defineProps<{ kind: TopologyEntry['key']; machines?: TopologyMachine[]; detected?: TopologyMachine; disabled: boolean }>()
const point = defineModel<Partial<EntryPoint>>({ required: true })
const { t } = useI18n()
const id = useId()

const machine = computed(() => props.machines?.find((m) => m.settingKeys.includes(point.value.hostId ?? '')))
// The port chosen earlier stays listed when its container is stopped or gone.
const ports = computed(() => {
  const list = (machine.value?.ports ?? []).filter((p) => p.scope !== 'internal').map(({ key, containers }) => ({ key, containers }))
  const chosen = point.value.portId
  return chosen && !list.some((p) => p.key === chosen) ? [...list, { key: chosen, containers: [] }] : list
})
function setHost(hostId: string): void {
  point.value.hostId = hostId
  point.value.portId = ''
  // The address stays known to what reads the map without the list of the guests.
  const chosen = props.machines?.find((m) => m.settingKeys[0] === hostId)
  if (chosen?.kind === 'guest') point.value.ip = chosen.ips[0] ?? ''
}
</script>
