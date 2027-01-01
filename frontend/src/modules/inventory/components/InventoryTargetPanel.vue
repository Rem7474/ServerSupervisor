<template>
  <div>
    <div
      v-if="error"
      class="alert alert-danger"
      role="alert"
    >
      {{ error }}
    </div>
    <LoadingSkeleton
      v-if="loading && !target"
      variant="card"
    />
    <template v-else-if="target">
      <div class="card mb-3">
        <div class="card-body d-flex flex-wrap align-items-center gap-3">
          <InventoryStatusBadge :status="target.status" />
          <span v-if="target.collected_at">{{ t('inventory.readAt', { time: formatRelativeTime(target.collected_at) }) }}</span>
          <span
            v-if="reason(target)"
            class="text-break"
          >{{ reason(target) }}</span>
          <VulnMachineBadge
            :target-id="target.id"
            :name="target.name"
            class="ms-md-auto"
          />
        </div>
      </div>

      <div
        v-if="target.sections?.length"
        class="row row-cards mb-3"
      >
        <div
          v-for="s in sortSections(target.sections)"
          :key="s.name"
          class="col-sm-6 col-xl-3"
          :data-test="`section-${s.name}`"
        >
          <div class="card card-sm h-100">
            <div class="card-body">
              <div class="d-flex justify-content-between gap-2">
                <span class="subheader">{{ sectionLabel(s.name) }}</span>
                <component
                  :is="sectionIcon(s).icon"
                  :size="16"
                  class="flex-shrink-0"
                  :class="sectionIcon(s).color"
                  aria-hidden="true"
                />
              </div>
              <div
                class="fw-medium text-break"
                :class="{ 'text-warning': s.status === 'unknown' }"
              >
                {{ sectionValue(s) }}
              </div>
              <div
                v-if="s.name === 'security_updates' && target.security_updates_incomplete"
                class="small text-warning"
              >
                {{ t('inventory.updatesIncomplete') }}
              </div>
              <div
                v-if="s.status !== 'ok' && s.reason"
                class="small text-break"
              >
                {{ s.reason }}
              </div>
              <div class="small text-secondary">
                {{ formatDateTime(s.collected_at) }}
                <span
                  v-if="s.source"
                  class="text-break"
                >· {{ s.source }}</span>
              </div>
              <div
                v-if="s.status === 'unknown' && s.last_ok_at"
                class="small text-secondary"
              >
                {{ t('inventory.lastOk', { date: formatDateTime(s.last_ok_at) }) }}
              </div>
              <div
                v-if="s.details.lists_updated_at"
                class="small text-secondary"
              >
                {{ t('inventory.listsUpdated', { time: formatRelativeTime(s.details.lists_updated_at) }) }}
              </div>
            </div>
          </div>
        </div>
      </div>

      <div
        v-if="target.sections?.length"
        class="card"
      >
        <div class="card-header d-flex flex-wrap gap-2">
          <h3 class="card-title me-auto">
            {{ t('inventory.componentsTitle') }}
          </h3>
          <select
            v-model="kind"
            class="form-select form-select-sm w-auto"
            :aria-label="t('inventory.colKind')"
          >
            <option value="">
              {{ t('inventory.allKinds') }}
            </option>
            <option
              v-for="k in COMPONENT_KINDS"
              :key="k"
              :value="k"
            >
              {{ kindLabel(k) }}
            </option>
          </select>
          <input
            v-model="name"
            type="search"
            class="form-control form-control-sm w-auto"
            maxlength="100"
            :placeholder="t('common.search')"
            :aria-label="t('inventory.searchPlaceholder')"
            data-test="component-search"
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
            enterkeyhint="search"
          >
        </div>
        <div class="table-responsive">
          <table class="table table-vcenter card-table">
            <thead>
              <tr>
                <th>{{ t('inventory.colName') }}</th>
                <th>{{ t('inventory.colVersion') }}</th>
                <th class="d-none d-md-table-cell">
                  {{ t('inventory.colKind') }}
                </th>
                <th class="d-none d-md-table-cell">
                  {{ t('inventory.colReadAt') }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!components.length">
                <td colspan="4">
                  <LoadingSkeleton
                    v-if="componentsLoading"
                    variant="table"
                    :lines="4"
                  />
                  <EmptyState
                    v-else
                    :title="t('inventory.noComponents')"
                  />
                </td>
              </tr>
              <tr
                v-for="c in components"
                :key="c.id"
              >
                <td class="text-break">
                  <span class="fw-medium">{{ c.name }}</span>
                  <span
                    v-if="c.scope"
                    class="text-secondary"
                  > · {{ c.scope }}</span>
                  <div
                    v-if="c.image"
                    class="small text-secondary"
                  >
                    {{ imageReference(c) }}
                  </div>
                </td>
                <td class="text-break">
                  <span
                    v-if="c.version && c.installed_version"
                    class="font-monospace small"
                  >{{ c.installed_version }} → {{ c.version }}</span>
                  <span
                    v-else-if="c.version"
                    class="font-monospace small"
                  >{{ c.version }}</span>
                  <template v-else>
                    <span class="text-warning">{{ t('inventory.versionUnknown') }}</span>
                    <div
                      v-if="c.last_known_version"
                      class="small text-secondary"
                    >
                      {{ t('inventory.lastKnown', { version: c.last_known_version, date: formatDateTime(c.last_known_at) }) }}
                    </div>
                  </template>
                </td>
                <td class="text-secondary d-none d-md-table-cell">
                  {{ kindLabel(c.kind) }}
                </td>
                <td class="text-secondary small text-nowrap d-none d-md-table-cell">
                  {{ formatDateTime(c.collected_at) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div
          v-if="hasMore"
          class="card-footer text-center"
        >
          <button
            type="button"
            class="btn btn-sm"
            :disabled="componentsLoading"
            data-test="load-more"
            @click="loadMore"
          >
            {{ t('inventory.showMore') }}
          </button>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { toRef, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconAlertTriangle, IconCircleCheck, IconExclamationCircle, IconMinus } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import InventoryStatusBadge from './InventoryStatusBadge.vue'
import { formatRelativeTime } from '../../../composables/useDateFormatter'
import { COMPONENT_KINDS, useInventoryTarget } from '../lib/useInventoryTarget'
import { useInventoryText } from '../lib/useInventoryText'
import type { InventorySection } from '../../../types/generated'
import { formatDateTime } from '../../../utils/formatters'
import { imageReference, sortSections } from '../lib/inventory'
import { VulnMachineBadge } from '../../vulnwatch/public'

const props = defineProps<{ targetId: string }>()
const emit = defineEmits<{ loaded: [name: string] }>()
const { t } = useI18n()
const { sectionLabel, kindLabel, reason } = useInventoryText()
const { target, loading, error, components, hasMore, componentsLoading, kind, name, loadMore } =
  useInventoryTarget(toRef(props, 'targetId'))

// Read correctly, but announcing something to do: no reassuring check mark.
function needsAction(s: InventorySection): boolean {
  return !!s.details.reboot_required
    || (s.name === 'security_updates' && (s.components > 0 || !!target.value?.security_updates_incomplete))
}

function sectionIcon(s: InventorySection): { icon: Component; color: string } {
  if (s.status === 'not_applicable') return { icon: IconMinus, color: 'text-secondary' }
  if (s.status !== 'ok') return { icon: IconAlertTriangle, color: 'text-warning' }
  if (needsAction(s)) return { icon: IconExclamationCircle, color: 'text-warning' }
  return { icon: IconCircleCheck, color: 'text-success' }
}

function sectionValue(s: InventorySection): string {
  if (s.status === 'not_applicable') return t('inventory.notApplicable')
  if (s.status !== 'ok') return t('inventory.unreadable')
  if (s.name === 'reboot') return s.details.reboot_required ? t('inventory.rebootRequired') : t('inventory.rebootNone')
  if (s.name === 'os') return target.value?.os ?? ''
  if (s.name === 'kernel') {
    const version = target.value?.kernel ?? ''
    return s.details.shared_kernel ? t('inventory.kernelShared', { version }) : version
  }
  if (s.name === 'security_updates') return s.components > 0 ? t('inventory.updatesPending', s.components) : t('inventory.updatesNone')
  const total = t('inventory.elements', s.components)
  return s.unknown > 0 ? `${total}, ${t('inventory.elementsUnknown', s.unknown)}` : total
}

watch(() => target.value?.name, (loaded) => { if (loaded) emit('loaded', loaded) }, { immediate: true })
</script>
