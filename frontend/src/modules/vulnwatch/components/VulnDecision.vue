<template>
  <section>
    <h3 class="h4 mb-2">
      {{ t('vulnwatch.myDecision') }}
    </h3>

    <form
      v-if="form"
      ref="formRef"
      data-test="decision-form"
      @submit.prevent="submit"
    >
      <p class="mb-2">
        {{ t('vulnwatch.acceptingAt', { priority: form.priority }) }}
      </p>
      <label
        class="form-label required"
        :for="`${uid}-reason`"
      >{{ t('vulnwatch.reason') }}</label>
      <textarea
        :id="`${uid}-reason`"
        v-model="form.reason"
        class="form-control mb-2"
        rows="3"
        :maxlength="REASON_MAX"
        :readonly="saving"
        required
      />
      <label
        class="form-label"
        :for="`${uid}-review`"
      >{{ t('vulnwatch.reviewOn') }}</label>
      <input
        :id="`${uid}-review`"
        v-model="form.reviewOn"
        type="date"
        class="form-control mb-1"
        :min="today"
        :readonly="saving"
      >
      <div class="form-hint mb-2">
        {{ t('vulnwatch.reviewOnHint') }}
      </div>
      <div
        v-if="failure"
        class="alert alert-danger"
        role="alert"
        data-test="decision-error"
      >
        {{ failure }}
      </div>
      <div class="d-flex flex-wrap gap-2">
        <button
          type="submit"
          class="btn btn-primary"
          :disabled="saving || !form.reason.trim()"
        >
          {{ t('vulnwatch.acceptRisk') }}
        </button>
        <button
          type="button"
          class="btn"
          @click="cancel"
        >
          {{ t('common.cancel') }}
        </button>
      </div>
    </form>

    <template v-else>
      <div
        v-if="item.decision"
        data-test="decision"
      >
        <div class="fw-medium">
          {{ t('vulnwatch.acceptedOn', {
            priority: item.decision.priority,
            date: formatDateLong(item.decision.accepted_at),
            user: item.decision.accepted_by,
          }) }}
        </div>
        <div class="vuln-text text-break">
          {{ item.decision.reason }}
        </div>
        <div
          v-if="item.decision.review_on"
          class="text-secondary small"
        >
          {{ t('vulnwatch.reviewPlanned', { date: formatDateLong(calendarDay(item.decision.review_on)) }) }}
        </div>
      </div>
      <p
        v-else-if="!manage || !isOpen(item)"
        class="text-secondary mb-0"
      >
        {{ t('vulnwatch.noDecision') }}
      </p>
      <div
        v-if="failure"
        class="alert alert-danger mt-2 mb-0"
        role="alert"
      >
        {{ failure }}
      </div>
      <div
        v-if="manage && (item.decision || isOpen(item))"
        class="d-flex flex-wrap gap-2"
        :class="{ 'mt-2': item.decision }"
      >
        <template v-if="item.decision">
          <button
            v-if="isOpen(item)"
            type="button"
            class="btn"
            data-test="edit-decision"
            @click="open"
          >
            {{ t('vulnwatch.editDecision') }}
          </button>
          <button
            type="button"
            class="btn"
            data-test="revoke"
            @click="revoke"
          >
            {{ t('vulnwatch.revoke') }}
          </button>
        </template>
        <button
          v-else-if="!acceptElsewhere"
          type="button"
          class="btn"
          data-test="accept"
          @click="open"
        >
          {{ t('vulnwatch.acceptRisk') }}
        </button>
      </div>
    </template>

    <form
      v-if="manage"
      class="mt-4"
      data-test="comment-form"
      @submit.prevent="saveComment"
    >
      <label
        class="form-label"
        :for="`${uid}-comment`"
      >{{ t('vulnwatch.comment') }}</label>
      <textarea
        :id="`${uid}-comment`"
        class="form-control mb-2"
        rows="3"
        :value="comment"
        :maxlength="COMMENT_MAX"
        :readonly="savingComment"
        @input="draft = ($event.target as HTMLTextAreaElement).value"
      />
      <div
        v-if="commentFailure"
        class="alert alert-danger"
        role="alert"
      >
        {{ commentFailure }}
      </div>
      <button
        type="submit"
        class="btn"
        :disabled="!commentDirty || savingComment"
      >
        {{ t('vulnwatch.saveComment') }}
      </button>
    </form>
    <div
      v-else-if="item.owner_comment"
      class="mt-3"
      data-test="comment"
    >
      <div class="form-label">
        {{ t('vulnwatch.comment') }}
      </div>
      <div class="vuln-text text-break">
        {{ item.owner_comment }}
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { revealOnOpen } from '../../../composables/useReveal'
import { can } from '../../../shared/auth'
import type { Vulnerability } from '../../../types/generated'
import { formatDateLong } from '../../../utils/formatters'
import { COMMENT_MAX, REASON_MAX, useVulnDecision } from '../lib/useVulnDecision'
import { calendarDay, isOpen } from '../lib/vulnwatch'

/** `acceptElsewhere`: the window around this offers to accept the risk, through `open`. */
const props = defineProps<{ item: Vulnerability; acceptElsewhere?: boolean }>()
const uid = useId()
const { t } = useI18n()
const manage = computed(() => can('vulnwatch.manage'))
const {
  today, form, failure, open, cancel, submit, revoke, saving,
  draft, comment, commentDirty, commentFailure, saveComment, savingComment,
} = useVulnDecision(() => props.item)

const formRef = ref<HTMLElement | null>(null)
revealOnOpen(() => !!form.value, () => formRef.value)
defineExpose({ open, editing: computed(() => !!form.value) })
</script>

<style scoped>
.vuln-text {
  white-space: pre-wrap;
}
</style>
