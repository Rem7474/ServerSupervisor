<template>
  <div class="card mb-4">
    <div class="card-header d-flex flex-wrap flex-sm-nowrap align-items-center gap-2">
      <div class="me-auto">
        <h3 class="card-title mb-0">
          {{ t('ups.connectionsTitle') }}
        </h3>
        <div class="text-secondary small">
          {{ t('ups.connectionsHint') }}
        </div>
      </div>
      <button
        type="button"
        class="btn btn-sm btn-primary flex-shrink-0"
        data-test="add-connection"
        @click="openForm(null)"
      >
        <IconPlus
          :size="16"
          class="icon me-1"
        />
        {{ t('ups.addConnection') }}
      </button>
    </div>
    <div
      v-if="loadError || message"
      class="alert m-3 mb-0"
      :class="loadError || !message?.ok ? 'alert-danger' : 'alert-success'"
      :role="loadError || !message?.ok ? 'alert' : 'status'"
    >
      {{ loadError || message?.text }}
    </div>
    <LoadingSkeleton
      v-if="loading"
      variant="list"
    />
    <EmptyState
      v-else-if="!connections.length && !loadError"
      :icon="IconPlugConnected"
      :title="t('ups.noConnections')"
      :subtitle="t('ups.noConnectionsHint')"
    />
    <div
      v-else
      class="list-group list-group-flush"
    >
      <div
        v-for="c in connections"
        :key="c.id"
        class="list-group-item d-flex flex-wrap align-items-center gap-2"
        :data-test="`connection-${c.name}`"
      >
        <div class="me-auto text-break">
          <div>
            <span class="fw-medium me-2">{{ c.name }}</span>
            <span
              class="badge"
              :class="status(c).class"
            >{{ status(c).text }}</span>
          </div>
          <div class="text-secondary small">
            <span class="font-monospace">{{ c.host }}:{{ c.port }}</span>
            · {{ t('ups.count', { n: c.ups_count }, c.ups_count) }}
            · {{ c.has_password ? t('ups.withUser', { user: c.username }) : t('ups.readOnly') }}
          </div>
          <div
            v-if="c.enabled && c.last_error_reason"
            class="text-danger small"
          >
            {{ connectionReason(c.last_error_reason) }}
            <template v-if="c.last_success_at">
              · {{ t('ups.lastContact', { when: formatRelativeTime(c.last_success_at) }) }}
            </template>
          </div>
        </div>
        <div class="text-nowrap">
          <button
            type="button"
            class="btn btn-icon btn-sm btn-ghost-secondary"
            :title="t('ups.edit')"
            :aria-label="t('ups.editAria', { name: c.name })"
            @click="openForm(c)"
          >
            <IconPencil :size="16" />
          </button>
          <button
            type="button"
            class="btn btn-icon btn-sm btn-ghost-secondary"
            :title="t('ups.pollNow')"
            :aria-label="t('ups.pollNowAria', { name: c.name })"
            :disabled="polling || !c.enabled"
            @click="poll(c)"
          >
            <IconRefresh :size="16" />
          </button>
          <button
            type="button"
            class="btn btn-icon btn-sm btn-ghost-danger"
            :title="t('common.delete')"
            :aria-label="t('ups.deleteAria', { name: c.name })"
            @click="remove(c)"
          >
            <IconTrash :size="16" />
          </button>
        </div>
      </div>
    </div>
    <UPSConnectionDialog
      v-model:form="form"
      :open="open"
      :editing="editing"
      :saving="saving"
      :testing="testing"
      :error="formError"
      :tested="tested"
      @submit="save"
      @test="test"
      @close="close"
    />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconPencil, IconPlugConnected, IconPlus, IconRefresh, IconTrash } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { formatRelativeTime } from '../../../composables/useDateFormatter'
import type { UPSConnection } from '../../../types/generated'
import { connectionReason } from '../lib/ups'
import { useUPSConnections } from '../lib/useUPSConnections'
import UPSConnectionDialog from './UPSConnectionDialog.vue'

const { t } = useI18n()
const {
  connections, loading, loadError, message, open, editing, form, formError, tested, saving, testing, polling,
  openForm, close, save, test, poll, remove,
} = useUPSConnections()

function status(c: UPSConnection): { class: string; text: string } {
  if (!c.enabled) return { class: 'bg-secondary-lt text-secondary', text: t('ups.state.paused') }
  if (c.last_error_reason) return { class: 'bg-danger-lt text-danger', text: t('ups.connectionDown') }
  return c.last_success_at
    ? { class: 'bg-success-lt text-success', text: t('ups.connectionUp') }
    : { class: 'bg-secondary-lt text-secondary', text: t('ups.connectionPending') }
}
</script>
