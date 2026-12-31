<template>
  <template v-if="open">
    <div
      ref="modalRef"
      class="modal modal-blur fade show d-block"
      tabindex="-1"
      role="dialog"
      aria-modal="true"
      :aria-labelledby="`${uid}-title`"
      data-test="detail"
    >
      <div class="modal-dialog modal-lg modal-dialog-centered modal-dialog-scrollable modal-fullscreen-sm-down">
        <div class="modal-content">
          <div class="modal-header">
            <h2
              :id="`${uid}-title`"
              class="modal-title text-break"
            >
              {{ item?.product ?? t('vulnwatch.vulnerability') }}
            </h2>
            <button
              type="button"
              class="btn-close"
              :aria-label="t('common.close')"
              @click="emit('close')"
            />
          </div>
          <div class="modal-body">
            <template v-if="item">
              <div class="d-flex flex-wrap align-items-center gap-2 mb-3">
                <VulnPriorityBadge :priority="item.priority" />
                <VulnStatusBadge :status="shownStatus(item)" />
                <VulnDecisionNotice :decision="isOpen(item) ? item.decision : undefined" />
              </div>
              <VulnDetails
                :item="item"
                :now="now"
              />
              <hr>
              <VulnDecision
                :key="item.id"
                ref="decisionRef"
                :item="item"
                :accept-elsewhere="phone"
              />
              <div
                v-if="failure"
                class="alert alert-danger mt-3 mb-0"
                role="alert"
              >
                {{ failure }}
              </div>
            </template>
            <LoadingSkeleton
              v-else-if="loading"
              variant="list"
            />
            <div
              v-else-if="error"
              class="alert alert-danger mb-0"
              role="alert"
            >
              {{ error }}
            </div>
            <EmptyState
              v-else
              :title="t('vulnwatch.unknownItem')"
              data-test="unknown-item"
            />
          </div>
          <div class="modal-footer">
            <button
              v-if="item && can('vulnwatch.manage')"
              type="button"
              class="btn me-auto"
              :class="phone ? 'btn-ghost-danger' : 'btn-danger'"
              :disabled="removing"
              data-test="delete"
              @click="emit('remove', item)"
            >
              <IconTrash
                :size="16"
                class="icon"
                aria-hidden="true"
              />
              {{ t('common.delete') }}
            </button>
            <button
              type="button"
              class="btn d-none d-sm-inline-flex"
              @click="emit('close')"
            >
              {{ t('common.close') }}
            </button>
            <button
              v-if="phone && item && can('vulnwatch.manage') && isOpen(item) && !item.decision && !decisionRef?.editing"
              type="button"
              class="btn btn-primary"
              data-test="accept-footer"
              @click="decisionRef?.open()"
            >
              {{ t('vulnwatch.acceptRisk') }}
            </button>
          </div>
        </div>
      </div>
    </div>
    <div class="modal-backdrop fade show" />
  </template>
</template>

<script setup lang="ts">
import { ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconTrash } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { useMediaQuery } from '../../../composables/useMediaQuery'
import { useModalChrome } from '../../../composables/useModalChrome'
import { can } from '../../../shared/auth'
import type { Vulnerability } from '../../../types/generated'
import { isOpen, shownStatus } from '../lib/vulnwatch'
import VulnDecision from './VulnDecision.vue'
import VulnDecisionNotice from './VulnDecisionNotice.vue'
import VulnDetails from './VulnDetails.vue'
import VulnPriorityBadge from './VulnPriorityBadge.vue'
import VulnStatusBadge from './VulnStatusBadge.vue'

const props = defineProps<{
  open: boolean
  /** Undefined while it is being read, or when no line has that address. */
  item?: Vulnerability
  loading: boolean
  error: string
  failure: string
  removing: boolean
  now: number
}>()
const emit = defineEmits<{ close: []; remove: [item: Vulnerability] }>()

const uid = useId()
const { t } = useI18n()
const modalRef = ref<HTMLElement | null>(null)
const decisionRef = ref<InstanceType<typeof VulnDecision> | null>(null)
const phone = useMediaQuery('(max-width: 575.98px)')
useModalChrome(modalRef, () => props.open, { onClose: () => emit('close'), autoFocus: 'first' })
</script>
