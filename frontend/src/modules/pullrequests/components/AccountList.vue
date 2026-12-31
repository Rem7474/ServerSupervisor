<template>
  <section
    v-if="overview.accounts.length"
    class="border-top"
  >
    <div
      v-if="failure"
      class="alert alert-danger m-3 mb-0"
      role="alert"
    >
      {{ failure }}
    </div>
    <div class="list-group list-group-flush">
      <h4 class="subheader list-group-item border-0 pb-0 mb-0">
        {{ t('pullrequests.accounts') }}
      </h4>
      <div
        v-for="a in overview.accounts"
        :key="a.id"
        class="list-group-item d-flex flex-wrap align-items-center gap-2"
        data-test="account"
      >
        <div class="me-auto text-break">
          <div>
            <span class="fw-medium me-2">{{ a.name }}</span>
            <span
              class="badge me-1 bg-secondary-lt text-secondary"
            >{{ t(a.kind === 'token' ? 'pullrequests.kindToken' : 'pullrequests.kindApp') }}</span>
            <span
              v-if="!a.installed"
              class="badge bg-warning-lt text-warning"
            >{{ t('pullrequests.notInstalled') }}</span>
            <span
              v-else-if="a.last_error_reason"
              class="badge bg-danger-lt text-danger"
            >{{ t('pullrequests.inError') }}</span>
          </div>
          <div
            v-if="a.installed && a.last_error_reason"
            class="text-danger small"
          >
            {{ reasonText(a.last_error_reason) }}
          </div>
          <div
            v-if="a.installed && a.last_error_reason && a.last_success_at"
            class="text-secondary small"
          >
            {{ t('pullrequests.lastSuccess', { when: formatRelativeTime(a.last_success_at) }) }}
          </div>
        </div>
        <div
          v-if="can('pullrequests.manage')"
          class="d-flex flex-wrap align-items-center gap-2"
        >
          <a
            v-if="!a.installed"
            :href="a.manage_url"
            class="btn btn-sm btn-primary"
          >{{ t('pullrequests.finishInstall') }}</a>
          <button
            v-else
            type="button"
            class="btn btn-sm"
            :aria-label="t('pullrequests.chooseAria', { name: a.name })"
            data-test="choose"
            @click="emit('choose', a.id)"
          >
            {{ t('pullrequests.chooseRepositories') }}
          </button>
          <a
            v-if="a.installed && a.manage_url"
            :href="a.manage_url"
            target="_blank"
            rel="noopener noreferrer"
            class="btn btn-icon btn-sm btn-ghost-secondary"
            :title="t('pullrequests.manageOnGitHub')"
            :aria-label="t('pullrequests.manageOnGitHub')"
          ><IconExternalLink :size="16" /></a>
          <button
            v-if="a.kind === 'token'"
            type="button"
            class="btn btn-icon btn-sm px-2 px-md-0 btn-ghost-secondary"
            :title="t('pullrequests.replaceToken')"
            :aria-label="t('pullrequests.replaceTokenAria', { name: a.name })"
            data-test="replace-token"
            @click="edit(a)"
          >
            <IconKey :size="16" />
            <span class="d-md-none ms-1">{{ t('pullrequests.tokenShort') }}</span>
          </button>
          <button
            type="button"
            class="btn btn-icon btn-sm btn-ghost-danger ms-auto ms-md-0"
            :title="t('common.delete')"
            :aria-label="t('pullrequests.deleteAccountAria', { name: a.name })"
            data-test="delete-account"
            @click="remove(a)"
          >
            <IconTrash :size="16" />
          </button>
        </div>
      </div>
    </div>
    <PullModal
      :open="!!editing"
      :title="t('pullrequests.replaceTokenTitle', { name: editing?.name ?? '' })"
      submits
      @close="editing = undefined"
      @submit="save"
    >
      <label
        class="form-label required"
        :for="`${uid}-token`"
      >{{ t('pullrequests.token') }}</label>
      <input
        :id="`${uid}-token`"
        v-model="token"
        type="password"
        class="form-control"
        autocomplete="off"
        required
      >
      <div
        v-if="tokenError"
        class="alert alert-danger mt-3 mb-0"
        role="alert"
      >
        {{ tokenError }}
      </div>
      <template #footer>
        <button
          type="button"
          class="btn me-auto"
          @click="editing = undefined"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          type="submit"
          class="btn btn-primary"
          :disabled="writes.setToken.isPending.value"
        >
          {{ t('common.save') }}
        </button>
      </template>
    </PullModal>
  </section>
</template>

<script setup lang="ts">
import { ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconExternalLink, IconKey, IconTrash } from '@tabler/icons-vue'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { formatRelativeTime } from '../../../composables/useDateFormatter'
import { can } from '../../../shared/auth'
import type { GitAccount, GitOverview } from '../../../types/generated'
import { errorText, reasonText } from '../lib/pullrequests'
import { useConnectionWrites } from '../queries'
import PullModal from './PullModal.vue'

defineProps<{ overview: GitOverview }>()
const emit = defineEmits<{ choose: [accountId: string] }>()

const uid = useId()
const { t } = useI18n()
const { confirm } = useConfirmDialog()
const writes = useConnectionWrites()
const failure = ref('')
const editing = ref<GitAccount>()
const token = ref('')
const tokenError = ref('')

function edit(account: GitAccount): void {
  editing.value = account
  token.value = ''
  tokenError.value = ''
}

async function save(): Promise<void> {
  if (!editing.value) return
  tokenError.value = ''
  try {
    await writes.setToken.mutateAsync({ id: editing.value.id, token: token.value })
    editing.value = undefined
    token.value = ''
  } catch (e: unknown) {
    tokenError.value = errorText(e, 'save')
  }
}

async function remove(account: GitAccount): Promise<void> {
  const ok = await confirm({
    title: t('pullrequests.deleteAccountTitle'),
    message: t(account.kind === 'token' ? 'pullrequests.deleteTokenMessage' : 'pullrequests.deleteAppMessage', { name: account.name }),
    okLabel: t('common.delete'),
    destructive: true,
  })
  if (!ok) return
  failure.value = ''
  try {
    await writes.deleteAccount.mutateAsync(account.id)
  } catch (e: unknown) {
    failure.value = errorText(e, 'save')
  }
}
</script>
