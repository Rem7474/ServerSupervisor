<template>
  <div>
    <div
      v-if="error"
      class="alert alert-danger"
      role="alert"
      data-test="controls-error"
    >
      {{ error }}
    </div>
    <div
      v-if="sent"
      class="alert alert-info"
      role="status"
      data-test="controls-sent"
    >
      {{ sent }}
    </div>
    <LoadingSkeleton
      v-if="loading"
      variant="list"
    />
    <template v-if="controls">
      <div
        v-if="!controls.can_write"
        class="alert alert-warning"
        role="status"
      >
        {{ t('ups.noUserHint') }}
        <router-link
          to="/settings?tab=integrations"
          class="alert-link"
        >
          {{ t('ups.openConnections') }}
        </router-link>
      </div>
      <div class="row row-cards">
        <div class="col-lg-6">
          <div class="card">
            <div class="card-header d-block">
              <h3 class="card-title">
                {{ t('ups.commandsTitle') }}
              </h3>
              <div
                v-if="feedback.length"
                class="text-secondary small"
              >
                {{ feedback.join(' · ') }}
              </div>
            </div>
            <div class="list-group list-group-flush">
              <div
                v-for="c in controls.commands"
                :key="c.name"
                class="list-group-item d-flex align-items-center gap-2"
                :data-test="`command-${c.name}`"
              >
                <div class="me-auto">
                  <div class="d-flex flex-wrap align-items-center gap-2">
                    {{ commandLabel(c.name) }}
                    <UPSRiskBadge :risk="c.risk" />
                  </div>
                  <div class="text-secondary small">
                    {{ commandHint(c.name) }}
                  </div>
                </div>
                <button
                  type="button"
                  class="btn flex-shrink-0"
                  :disabled="!controls.can_write || busy"
                  :aria-label="`${t('ups.send')} : ${commandLabel(c.name)}`"
                  @click="run(c)"
                >
                  {{ t('ups.send') }}
                </button>
              </div>
            </div>
            <EmptyState
              v-if="!controls.commands.length"
              :title="t('ups.noCommands')"
            />
          </div>
        </div>
        <div class="col-lg-6">
          <div class="card">
            <div class="card-header">
              <h3 class="card-title">
                {{ t('ups.settingsTitle') }}
              </h3>
            </div>
            <div class="list-group list-group-flush">
              <UPSSettingRow
                v-for="v in controls.variables"
                :key="v.name"
                :variable="v"
                :disabled="!controls.can_write || busy"
                :save="(value: string) => change(v, value)"
              />
            </div>
            <EmptyState
              v-if="!controls.variables.length"
              :title="t('ups.noSettings')"
            />
          </div>
        </div>
      </div>
      <details
        v-if="controls.blocked.length"
        class="mt-3 text-secondary"
        data-test="blocked"
      >
        <summary>{{ t('ups.blockedTitle', { n: controls.blocked.length }, controls.blocked.length) }}</summary>
        <p class="small mt-2 mb-1">
          {{ t('ups.blockedHint') }}
        </p>
        <span class="font-monospace small text-break">{{ controls.blocked.join(', ') }}</span>
      </details>
    </template>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import type { UPSDetail } from '../../../types/generated'
import { commandHint, commandLabel } from '../lib/ups'
import { useUPSControlPanel } from '../lib/useUPSControlPanel'
import UPSRiskBadge from './UPSRiskBadge.vue'
import UPSSettingRow from './UPSSettingRow.vue'

const props = defineProps<{ ups: UPSDetail }>()
const { t } = useI18n()
const { controls, loading, error, sent, busy, feedback, run, change } = useUPSControlPanel(() => props.ups)
</script>
