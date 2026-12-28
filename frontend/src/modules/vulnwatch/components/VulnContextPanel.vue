<template>
  <div class="card">
    <div class="card-body">
      <div
        v-if="loadError"
        class="alert alert-danger"
        role="alert"
      >
        {{ loadError }}
      </div>
      <LoadingSkeleton
        v-if="loading"
        variant="list"
      />
      <form
        v-else-if="context"
        @submit.prevent="submit"
      >
        <label
          class="form-label"
          :for="`${uid}-body`"
        >{{ t('vulnwatch.contextLabel') }}</label>
        <textarea
          :id="`${uid}-body`"
          class="form-control mb-1"
          rows="14"
          :value="body"
          :maxlength="CONTEXT_MAX"
          :readonly="!editable || saving"
          @input="edit(($event.target as HTMLTextAreaElement).value)"
        />
        <div class="form-hint mb-2">
          {{ t('vulnwatch.contextHint') }}
        </div>
        <div
          v-if="conflict"
          class="alert alert-warning"
          role="alert"
          data-test="conflict"
        >
          <div class="mb-2">
            {{ t('vulnwatch.contextConflict') }}
          </div>
          <button
            type="button"
            class="btn"
            @click="reload"
          >
            {{ t('vulnwatch.contextReload') }}
          </button>
        </div>
        <div
          v-if="failure"
          class="alert alert-danger"
          role="alert"
        >
          {{ failure }}
        </div>
        <div class="d-flex flex-wrap align-items-center gap-3">
          <button
            v-if="editable"
            type="submit"
            class="btn btn-primary"
            :disabled="!dirty || saving || conflict"
            data-test="save-context"
          >
            {{ t('vulnwatch.contextSave') }}
          </button>
          <span
            v-if="saved"
            class="text-success small"
            role="status"
          >{{ t('vulnwatch.contextSaved') }}</span>
          <span
            class="text-secondary small text-break"
            data-test="context-updated"
          >
            {{ context.updated_at
              ? t('vulnwatch.contextUpdated', { date: formatDateTime(context.updated_at), user: context.updated_by })
              : t('vulnwatch.contextNever') }}
          </span>
        </div>
      </form>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { can } from '../../../shared/auth'
import { formatDateTime } from '../../../utils/formatters'
import { CONTEXT_MAX, useVulnContext } from '../lib/useVulnContext'

const uid = useId()
const { t } = useI18n()
const editable = computed(() => can('vulnwatch.manage'))
const { context, body, dirty, conflict, failure, saved, loadError, loading, saving, edit, submit, reload } = useVulnContext()
</script>
