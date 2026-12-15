<template>
  <div data-test="scope-detail">
    <div
      v-if="loading"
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
      <h4 class="mb-2">
        {{ t('firewall.options') }}
      </h4>
      <dl class="row mb-3">
        <dt class="col-sm-3">
          {{ t('firewall.optEnable') }}
        </dt>
        <dd class="col-sm-9">
          {{ snapshot.options?.enable ? t('firewall.enabled') : t('firewall.disabled') }}
        </dd>
        <template
          v-for="p in policies"
          :key="p.key"
        >
          <template v-if="snapshot.options?.[p.key]">
            <dt class="col-sm-3">
              {{ t(p.label) }}
            </dt>
            <dd class="col-sm-9">
              <span
                class="badge"
                :class="snapshot.options[p.key] === 'ACCEPT' ? 'bg-warning-lt text-warning' : 'bg-secondary-lt text-secondary'"
              >{{ snapshot.options[p.key] }}</span>
            </dd>
          </template>
        </template>
      </dl>

      <h4 class="mb-2">
        {{ t('firewall.rules') }}
      </h4>
      <PveFirewallRulesTable :rules="snapshot.rules ?? []" />

      <template v-if="snapshot.ipsets?.length">
        <h4 class="mt-4 mb-2">
          {{ t('firewall.ipsets') }}
        </h4>
        <ul class="list-unstyled">
          <li
            v-for="s in snapshot.ipsets"
            :key="s.name"
            data-test="ipset"
          >
            <span class="fw-medium">{{ s.name }}</span>
            <span class="text-muted small"> · {{ t('firewall.entries', { count: s.entries?.length ?? 0 }, s.entries?.length ?? 0) }}</span>
            <div class="text-muted small font-monospace">
              {{ (s.entries ?? []).map((e) => e.cidr).join(', ') }}
            </div>
          </li>
        </ul>
      </template>

      <template v-if="snapshot.aliases?.length">
        <h4 class="mt-4 mb-2">
          {{ t('firewall.aliases') }}
        </h4>
        <ul class="list-unstyled font-monospace small">
          <li
            v-for="a in snapshot.aliases"
            :key="a.name"
          >
            {{ a.name }} = {{ a.cidr }}
          </li>
        </ul>
      </template>

      <template v-if="snapshot.groups?.length">
        <h4 class="mt-4 mb-2">
          {{ t('firewall.groups') }}
        </h4>
        <div
          v-for="g in snapshot.groups"
          :key="g.group"
          class="mb-3"
        >
          <div class="fw-medium">
            {{ g.group }}
            <span class="text-muted small">· {{ t('firewall.rulesCount', { count: g.rules?.length ?? 0 }, g.rules?.length ?? 0) }}</span>
          </div>
          <PveFirewallRulesTable :rules="g.rules ?? []" />
        </div>
      </template>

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
import PveFirewallRulesTable from './PveFirewallRulesTable.vue'
import type { PveFirewallScopeDetail } from '../../../types/pveFirewall'

const props = defineProps<{ detail: PveFirewallScopeDetail | null; loading: boolean; error: string }>()
const { t } = useI18n()

const snapshot = computed(() => props.detail?.snapshot ?? null)
const nics = computed(() => Object.entries(snapshot.value?.nics ?? {}))
const policies = [
  { key: 'policy_in', label: 'firewall.policyIn' },
  { key: 'policy_out', label: 'firewall.policyOut' },
  { key: 'policy_forward', label: 'firewall.policyForward' },
] as const
</script>
