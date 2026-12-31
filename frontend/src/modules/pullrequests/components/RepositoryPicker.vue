<template>
  <PullModal
    :open="!!account"
    :title="t('pullrequests.chooseTitle', { name: account?.name ?? '' })"
    large
    submits
    @close="emit('close')"
    @submit="save"
  >
    <div
      v-if="failure"
      class="alert alert-danger"
      role="alert"
    >
      {{ failure }}
    </div>
    <LoadingSkeleton
      v-if="loading && !failure"
      variant="list"
    />
    <template v-else-if="!loading && !loadFailed">
      <EmptyState
        v-if="!all.length"
        :icon="IconGitPullRequest"
        :title="t('pullrequests.noReadable')"
        :subtitle="account?.manage_url ? t('pullrequests.noReadableHint') : ''"
      />
      <template v-else>
        <div class="search">
          <input
            v-model="search"
            type="search"
            class="form-control"
            :placeholder="t('pullrequests.search')"
            :aria-label="t('pullrequests.search')"
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
            enterkeyhint="search"
            @keydown.enter.prevent
          >
        </div>
        <p class="text-secondary small">
          {{ t('pullrequests.claudeHint') }}
        </p>
        <p
          v-if="!shown.length"
          class="text-secondary text-center py-3 mb-0"
          data-test="no-option"
        >
          {{ t('pullrequests.noRepositoryMatch') }}
        </p>
        <div class="list-group list-group-flush">
          <div
            v-for="o in shown"
            :key="o.full_name"
            class="list-group-item px-0 d-flex flex-wrap align-items-center gap-2"
            data-test="option"
          >
            <label class="form-check mb-0 me-auto text-break tick">
              <input
                type="checkbox"
                class="form-check-input"
                :checked="o.tracked"
                @change="set(o, ($event.target as HTMLInputElement).checked, o.claude_visible)"
              >
              <span class="form-check-label">
                {{ o.full_name }}
                <span
                  v-if="o.private"
                  class="badge bg-secondary-lt text-secondary ms-1"
                >{{ t('pullrequests.private') }}</span>
              </span>
            </label>
            <label
              v-if="o.tracked"
              class="form-check form-switch mb-0 tick claude"
            >
              <input
                type="checkbox"
                class="form-check-input"
                :checked="o.claude_visible"
                :aria-label="t('pullrequests.claudeVisibleAria', { name: o.full_name })"
                @change="set(o, o.tracked, ($event.target as HTMLInputElement).checked)"
              >
              <span class="form-check-label">{{ t('pullrequests.claudeVisible') }}</span>
            </label>
          </div>
        </div>
      </template>
    </template>
    <template #footer>
      <span class="me-auto text-secondary small">
        <template v-if="!loading && !loadFailed">{{ t('pullrequests.trackedCount', { n: count }, count) }}</template>
      </span>
      <button
        type="button"
        class="btn"
        @click="emit('close')"
      >
        {{ t('common.cancel') }}
      </button>
      <button
        type="submit"
        class="btn btn-primary"
        :disabled="loading || loadFailed || saving"
      >
        {{ t('common.save') }}
      </button>
    </template>
  </PullModal>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconGitPullRequest } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import type { GitAccount } from '../../../types/generated'
import { useRepositoryChoice } from '../lib/useRepositoryChoice'
import PullModal from './PullModal.vue'

const props = defineProps<{ account?: GitAccount }>()
const emit = defineEmits<{ close: [] }>()

const { t } = useI18n()
const { shown, all, count, search, set, save, saving, loading, loadFailed, failure } =
  useRepositoryChoice(computed(() => props.account?.id ?? ''), () => emit('close'))
</script>

<style scoped>
.tick {
  min-height: 2rem;
  padding-top: 0.25rem;
}

/* Stays reachable while the list scrolls under it. */
.search {
  position: sticky;
  top: calc(-1 * var(--tblr-modal-padding));
  z-index: 2;
  margin: calc(-1 * var(--tblr-modal-padding)) -0.25rem 0;
  padding: var(--tblr-modal-padding) 0.25rem 0.5rem;
  background: var(--tblr-modal-bg);
}

/* On a phone the switch wraps: indented, it reads as part of its repository. */
@media (max-width: 575.98px) {
  .claude {
    flex-basis: 100%;
    margin-left: 1.5rem;
  }
}
</style>
