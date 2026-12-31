<template>
  <div class="card mb-4">
    <div class="card-header d-flex align-items-center justify-content-between">
      <h3 class="card-title mb-0">
        {{ t('settings.logsTitle') }}
      </h3>
      <router-link
        v-if="!disabled"
        to="/logs"
        class="btn btn-sm"
      >
        {{ t('settings.logsOpenViewer') }}
      </router-link>
    </div>

    <div
      v-if="disabled"
      class="card-body"
    >
      <p class="text-muted mb-0">
        {{ t('settings.logsDisabled') }}
      </p>
    </div>

    <template v-else>
      <div class="card-body border-bottom">
        <LoadingSkeleton
          v-if="loading && !status"
          variant="table"
        />
        <div
          v-else-if="status"
          class="row g-3"
        >
          <div class="col-6 col-md-3">
            <div class="text-muted small">
              {{ t('settings.logsStore') }}
            </div>
            <span :class="['badge', status.healthy ? 'bg-success-lt text-success' : 'bg-danger-lt text-danger']">
              {{ status.healthy ? t('settings.logsHealthy') : t('settings.logsUnhealthy') }}
            </span>
          </div>
          <div class="col-6 col-md-3">
            <div class="text-muted small">
              {{ t('settings.logsStorage') }}
            </div>
            <div class="fw-medium">
              {{ status.storage ? formatBytes(status.storage.dataBytes) : '-' }}
            </div>
          </div>
          <div class="col-6 col-md-3">
            <div class="text-muted small">
              {{ t('settings.logsFreeDisk') }}
            </div>
            <div class="fw-medium">
              {{ status.storage ? formatBytes(status.storage.freeDiskBytes) : '-' }}
            </div>
          </div>
          <div class="col-6 col-md-3">
            <div class="text-muted small">
              {{ t('settings.logsHosts') }}
            </div>
            <div class="fw-medium">
              {{ t('settings.logsHostsLines', { hosts: status.hosts?.length ?? 0, lines: formatNumber(totalLines) }) }}
            </div>
          </div>
        </div>
      </div>

      <div class="card-header d-flex align-items-center justify-content-between border-top-0">
        <h4 class="card-title mb-0">
          {{ t('settings.logsRulesTitle') }}
        </h4>
        <button
          v-if="authIsAdmin && !showForm"
          type="button"
          class="btn btn-sm btn-primary"
          @click="openCreate"
        >
          {{ t('settings.logsAddRule') }}
        </button>
      </div>
      <div class="card-body border-bottom py-2">
        <p class="text-muted small mb-0">
          {{ t('settings.logsRulesDesc') }}
        </p>
      </div>

      <div
        v-if="showForm && authIsAdmin"
        class="card-body border-bottom"
      >
        <div class="row g-3">
          <div class="col-md-4">
            <label
              :for="`${uid}-key`"
              class="form-label required"
            >{{ t('settings.logsRuleKey') }}</label>
            <input
              :id="`${uid}-key`"
              v-model="form.key"
              type="text"
              class="form-control"
              maxlength="64"
              :disabled="editingKey !== null"
              placeholder="oom_killer"
              autocapitalize="none"
              autocorrect="off"
              spellcheck="false"
            >
            <div class="form-hint">
              {{ t('settings.logsRuleKeyHint') }}
            </div>
          </div>
          <div class="col-md-5">
            <label
              :for="`${uid}-name`"
              class="form-label required"
            >{{ t('settings.name') }}</label>
            <input
              :id="`${uid}-name`"
              v-model="form.name"
              type="text"
              class="form-control"
              maxlength="255"
            >
          </div>
          <div class="col-md-3">
            <label
              :for="`${uid}-window`"
              class="form-label required"
            >{{ t('settings.logsRuleWindow') }}</label>
            <input
              :id="`${uid}-window`"
              v-model.number="form.window_seconds"
              type="number"
              min="60"
              max="86400"
              class="form-control"
            >
          </div>
          <div class="col-12">
            <label
              :for="`${uid}-query`"
              class="form-label required"
            >{{ t('settings.logsRuleQuery') }}</label>
            <input
              :id="`${uid}-query`"
              v-model="form.query"
              type="text"
              class="form-control font-monospace"
              placeholder="ident:=&quot;sshd&quot; &quot;Failed password&quot;"
              autocapitalize="none"
              autocorrect="off"
              spellcheck="false"
            >
            <div class="form-hint">
              {{ t('settings.logsRuleQueryHint') }}
            </div>
          </div>
          <div class="col-12">
            <label
              :for="`${uid}-desc`"
              class="form-label"
            >{{ t('settings.hostGroupDescriptionLabel') }}</label>
            <input
              :id="`${uid}-desc`"
              v-model="form.description"
              type="text"
              class="form-control"
            >
          </div>
        </div>
        <div class="mt-3 d-flex align-items-center gap-2">
          <button
            type="button"
            class="btn btn-primary"
            :disabled="saving"
            @click="save"
          >
            {{ saving ? t('common.saving') : (editingKey ? t('settings.update') : t('settings.create')) }}
          </button>
          <button
            type="button"
            class="btn"
            @click="cancel"
          >
            {{ t('settings.cancel') }}
          </button>
        </div>
      </div>

      <div
        v-if="error"
        class="card-body text-danger py-2"
        role="alert"
      >
        {{ error }}
      </div>

      <div class="table-responsive">
        <table class="table table-vcenter card-table">
          <thead>
            <tr>
              <th>{{ t('settings.name') }}</th>
              <th>{{ t('settings.logsRuleQuery') }}</th>
              <th>{{ t('settings.logsRuleWindow') }}</th>
              <th>{{ t('settings.logsRuleState') }}</th>
              <th v-if="authIsAdmin" />
            </tr>
          </thead>
          <tbody>
            <tr v-if="rules.length === 0">
              <td colspan="5">
                <EmptyState :title="t('settings.logsNoRules')" />
              </td>
            </tr>
            <tr
              v-for="rule in rules"
              :key="rule.key"
            >
              <td>
                <div class="fw-medium">
                  {{ rule.name }}
                  <span
                    v-if="rule.builtin"
                    class="badge bg-secondary-lt text-secondary ms-1"
                  >{{ t('settings.logsBuiltin') }}</span>
                </div>
                <div
                  v-if="rule.description"
                  class="text-muted small"
                >
                  {{ rule.description }}
                </div>
                <code class="small">log_detection:{{ rule.key }}</code>
              </td>
              <td><code class="small">{{ rule.query }}</code></td>
              <td>{{ formatDurationSecs(rule.window_seconds) }}</td>
              <td>
                <span :class="['badge', rule.enabled ? 'bg-success-lt text-success' : 'bg-secondary-lt text-secondary']">
                  {{ rule.enabled ? t('settings.logsEnabled') : t('settings.logsDisabledRule') }}
                </span>
              </td>
              <td
                v-if="authIsAdmin"
                class="text-end"
              >
                <button
                  type="button"
                  class="btn btn-sm btn-ghost-secondary"
                  @click="toggle(rule)"
                >
                  {{ rule.enabled ? t('settings.logsDisable') : t('settings.logsEnable') }}
                </button>
                <button
                  type="button"
                  class="btn btn-icon btn-sm btn-ghost-secondary"
                  :title="t('settings.update')"
                  :aria-label="t('settings.update')"
                  @click="openEdit(rule)"
                >
                  <IconPencil :size="16" />
                </button>
                <button
                  v-if="!rule.builtin"
                  type="button"
                  class="btn btn-icon btn-sm btn-ghost-danger"
                  :title="t('common.delete')"
                  :aria-label="t('common.delete')"
                  @click="confirmRemove(rule)"
                >
                  <IconTrash :size="16" />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { onMounted, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPencil, IconTrash } from '@tabler/icons-vue'
import { useLogDetection } from '../../composables/useLogDetection'
import { useConfirmDialog } from '../../composables/useConfirmDialog'
import { formatBytes, formatDurationSecs, formatNumber } from '../../utils/formatters'
import type { LogDetectionRule } from '../../types/logs'
import EmptyState from '../EmptyState.vue'
import LoadingSkeleton from '../LoadingSkeleton.vue'

withDefaults(defineProps<{ authIsAdmin?: boolean }>(), { authIsAdmin: false })

const uid = useId()
const { t } = useI18n()
const { confirm } = useConfirmDialog()
const {
  status, rules, loading, disabled, error, form, showForm, editingKey, saving, totalLines,
  load, openCreate, openEdit, cancel, save, toggle, remove,
} = useLogDetection(t('settings.saveError'))

onMounted(() => { void load() })

async function confirmRemove(rule: LogDetectionRule): Promise<void> {
  const ok = await confirm({
    title: t('settings.logsDeleteTitle'),
    message: t('settings.logsDeleteMessage', { name: rule.name }),
    variant: 'danger',
  })
  if (ok) await remove(rule)
}
</script>
