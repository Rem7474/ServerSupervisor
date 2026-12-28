<template>
  <div class="card mb-4">
    <div class="card-header d-flex flex-wrap align-items-center gap-2">
      <div class="me-auto">
        <h3 class="card-title mb-0">
          {{ t('pullrequests.connectionsTitle') }}
        </h3>
        <div class="text-secondary small">
          {{ t('pullrequests.connectionsHint') }}
        </div>
      </div>
      <ConnectActions
        v-if="overview"
        :busy="busy"
        :disabled="!overview.public_url || !!otherAddress"
        @connect="connect"
        @add="adding = true"
      />
    </div>
    <div
      v-if="connectError || loadError"
      class="alert alert-danger m-3 mb-0"
      role="alert"
    >
      {{ connectError || loadError }}
    </div>
    <LoadingSkeleton
      v-if="query.isPending.value"
      variant="list"
    />
    <template v-else-if="overview">
      <div
        v-if="!overview.public_url"
        class="alert alert-warning m-3"
        role="status"
      >
        {{ t('pullrequests.publicUrlMissing') }}
      </div>
      <div
        v-else-if="otherAddress"
        class="alert alert-warning m-3 text-break"
        role="status"
      >
        {{ t('pullrequests.otherAddress') }}
        <a
          :href="`${otherAddress}/settings?tab=integrations`"
          class="alert-link"
        >{{ otherAddress }}</a>
      </div>
      <EmptyState
        v-if="!overview.accounts.length && !overview.repositories.length"
        :icon="IconPlugConnected"
        :title="t('pullrequests.noConnection')"
        :subtitle="t('pullrequests.noConnectionHint')"
      />
      <template v-else>
        <AccountList
          :overview="overview"
          @choose="(id) => (choosing = id)"
        />
        <RepositoryList :overview="overview" />
      </template>
    </template>
    <RepositoryPicker
      :account="overview?.accounts.find((a) => a.id === choosing)"
      @close="choosing = ''"
    />
    <AddRepositoryModal
      :open="adding"
      :accounts="overview?.accounts ?? []"
      @close="adding = false"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPlugConnected } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { errorText } from '../lib/pullrequests'
import { useGitHubConnection } from '../lib/useGitHubConnection'
import { useOverview } from '../queries'
import AccountList from './AccountList.vue'
import AddRepositoryModal from './AddRepositoryModal.vue'
import ConnectActions from './ConnectActions.vue'
import RepositoryList from './RepositoryList.vue'
import RepositoryPicker from './RepositoryPicker.vue'

const { t } = useI18n()
// Only what is stored: GitHub is asked when a choice of repositories opens.
const query = useOverview()
const overview = computed(() => query.data.value)
const loadError = computed(() => errorText(query.error.value, 'load'))

const choosing = ref('')
const adding = ref(false)

const { busy, error: connectError, otherAddress, connect } = useGitHubConnection(
  computed(() => overview.value?.public_url),
  (accountId) => { choosing.value = accountId },
)
</script>
