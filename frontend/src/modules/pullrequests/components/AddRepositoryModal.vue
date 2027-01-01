<template>
  <PullModal
    :open="open"
    :title="t('pullrequests.addByAddress')"
    submits
    @close="emit('close')"
    @submit="save"
  >
    <div class="mb-3">
      <label
        class="form-label required"
        :for="`${uid}-url`"
      >{{ t('pullrequests.address') }}</label>
      <input
        :id="`${uid}-url`"
        v-model="url"
        type="text"
        inputmode="url"
        class="form-control"
        placeholder="https://github.com/owner/repository"
        autocomplete="off"
        required
        autocapitalize="none"
        autocorrect="off"
        spellcheck="false"
      >
    </div>
    <div class="mb-3">
      <label
        class="form-label"
        :for="`${uid}-access`"
      >{{ t('pullrequests.access') }}</label>
      <select
        :id="`${uid}-access`"
        v-model="access"
        class="form-select"
      >
        <option value="">
          {{ t('pullrequests.accessPublic') }}
        </option>
        <option value="token">
          {{ t('pullrequests.accessToken') }}
        </option>
        <option
          v-for="a in accounts.filter((x) => x.installed)"
          :key="a.id"
          :value="a.id"
        >
          {{ a.name }}
        </option>
      </select>
      <div class="form-hint mt-1">
        {{ t(access === '' ? 'pullrequests.publicHint' : 'pullrequests.accessHint') }}
      </div>
    </div>
    <div v-if="access === 'token'">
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
      <div class="form-hint mt-1">
        {{ t('pullrequests.tokenHint') }}
      </div>
    </div>
    <div
      v-if="failure"
      class="alert alert-danger mt-3 mb-0"
      role="alert"
    >
      {{ failure }}
    </div>
    <template #footer>
      <button
        type="button"
        class="btn me-auto"
        @click="emit('close')"
      >
        {{ t('common.cancel') }}
      </button>
      <button
        type="submit"
        class="btn btn-primary"
        :disabled="add.isPending.value"
      >
        {{ t('pullrequests.track') }}
      </button>
    </template>
  </PullModal>
</template>

<script setup lang="ts">
import { ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { GitAccount } from '../../../types/generated'
import { useConnectionWrites } from '../queries'
import { errorText } from '../lib/pullrequests'
import PullModal from './PullModal.vue'

const props = defineProps<{ open: boolean; accounts: GitAccount[] }>()
const emit = defineEmits<{ close: [] }>()

const uid = useId()
const { t } = useI18n()
const { add } = useConnectionWrites()
const url = ref('')
const access = ref('')
const token = ref('')
const failure = ref('')
watch(() => props.open, () => { url.value = ''; access.value = ''; token.value = ''; failure.value = '' })

async function save(): Promise<void> {
  failure.value = ''
  try {
    await add.mutateAsync({
      url: url.value,
      account_id: access.value === 'token' ? '' : access.value,
      token: access.value === 'token' ? token.value : '',
    })
    emit('close')
  } catch (e: unknown) {
    failure.value = errorText(e, 'save')
  }
}
</script>
