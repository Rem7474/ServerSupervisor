<template>
  <div data-test="scope-detail">
    <div
      v-if="loading && !detail"
      class="card-body"
    >
      <LoadingSkeleton
        variant="table"
        :lines="4"
      />
    </div>
    <div
      v-else-if="error"
      class="alert alert-danger m-3"
      role="alert"
    >
      {{ error }}
    </div>
    <EmptyState
      v-else-if="detail && !detail.snapshot"
      :title="t('firewall.unreadableScope')"
      data-test="unreadable-scope"
    />
    <div
      v-else-if="snapshot"
      class="card-body"
    >
      <PveFirewallOptions
        :kind="detail!.kind"
        :options="snapshot.options"
        :revision="detail!.revision ?? ''"
        :edit-target="editTarget"
        @changed="$emit('changed')"
      />

      <PveFirewallRuleSection
        :rules="snapshot.rules ?? []"
        :revision="detail!.revision ?? ''"
        :edit-target="editTarget"
        :macros="macros"
        :addresses="addresses"
        :groups="groups"
        :guests="guests"
        @changed="$emit('changed')"
      />

      <PveFirewallObjects
        :kind="detail!.kind"
        :snapshot="snapshot"
        :revision="detail!.revision ?? ''"
        :edit-target="editTarget"
        :macros="macros"
        :addresses="addresses"
        :guests="guests"
        @changed="$emit('changed')"
      />

      <template v-if="nics.length">
        <h4 class="mt-4 mb-2">
          {{ t('firewall.nics') }}
        </h4>
        <ul class="list-unstyled">
          <li
            v-for="[nic, on] in nics"
            :key="nic"
          >
            <span class="font-monospace">{{ nic }}</span>
            <span
              class="badge ms-2"
              :class="on ? 'bg-success-lt text-success' : 'bg-secondary-lt text-secondary'"
            >{{ on ? t('firewall.nicFirewallOn') : t('firewall.nicFirewallOff') }}</span>
          </li>
        </ul>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '../../EmptyState.vue'
import LoadingSkeleton from '../../LoadingSkeleton.vue'
import PveFirewallObjects from './PveFirewallObjects.vue'
import PveFirewallOptions from './PveFirewallOptions.vue'
import PveFirewallRuleSection from './PveFirewallRuleSection.vue'
import { usePveFirewallSuggestions } from '../../../composables/usePveFirewallSuggestions'
import type { PveFirewallScopeDetail, PveFirewallTarget } from '../../../types/pveFirewall'

const props = withDefaults(defineProps<{
  detail: PveFirewallScopeDetail | null
  loading: boolean
  error: string
  /** Set for an administrator: the configuration of this scope becomes editable. */
  editTarget?: PveFirewallTarget | null
  /** "node/vmid" of the connection's guests, to try a group rule on. */
  guests?: string[]
}>(), {
  editTarget: null,
  guests: () => [],
})
defineEmits<{ changed: [] }>()
const { t } = useI18n()

const snapshot = computed(() => props.detail?.snapshot ?? null)
const nics = computed(() => Object.entries(snapshot.value?.nics ?? {}))
const { macros, groups, addresses } = usePveFirewallSuggestions(() => props.editTarget, () => props.detail)
</script>
