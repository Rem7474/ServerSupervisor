<template>
  <PageLayout :title="t('pullrequests.title')">
    <div
      v-if="connectError"
      class="alert alert-danger"
      role="alert"
    >
      {{ connectError }}
    </div>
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
    <template v-else-if="overview">
      <div
        v-if="!overview.accounts.length && !overview.repositories.length"
        class="card"
        data-test="empty"
      >
        <EmptyState
          :icon="IconGitPullRequest"
          class="px-3"
          :title="t('pullrequests.emptyTitle')"
          :subtitle="t('pullrequests.emptyHint')"
        />
        <ConnectActions
          v-if="can('pullrequests.manage')"
          class="justify-content-center pb-4 px-3"
          :public-url="overview.public_url"
          :other-address="otherAddress"
          :busy="connecting"
          @connect="connect"
          @add="adding = true"
        />
      </div>
      <EntityTabShell
        v-else
        v-model="tab"
        :tabs="tabs"
      >
        <template #list>
          <PullListPanel
            :overview="overview"
            :pulls="pulls"
            @open="(id) => (itemId = String(id))"
            @manage="tab = 'repositories'"
          />
        </template>
        <template #repositories>
          <ConnectActions
            v-if="can('pullrequests.manage')"
            class="mb-3"
            :public-url="overview.public_url"
            :other-address="otherAddress"
            :busy="connecting"
            @connect="connect"
            @add="adding = true"
          />
          <AccountList
            :overview="overview"
            @choose="(id) => (choosing = id)"
          />
          <RepositoryList :overview="overview" />
        </template>
      </EntityTabShell>
    </template>
    <PullDetailModal
      :id="itemId"
      :repositories="overview?.repositories ?? []"
      @close="itemId = ''"
    />
    <RepositoryPicker
      :account="overview?.accounts.find((a) => a.id === choosing)"
      @close="choosing = ''"
    />
    <AddRepositoryModal
      :open="adding"
      :accounts="overview?.accounts ?? []"
      @close="adding = false"
      @added="tab = 'repositories'"
    />
  </PageLayout>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconGitPullRequest } from '@tabler/icons-vue'
import EmptyState from '../../../components/EmptyState.vue'
import EntityTabShell, { type EntityTab } from '../../../components/EntityTabShell.vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { can } from '../../../shared/auth'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import PageLayout from '../../../shared/ui/PageLayout.vue'
import AccountList from '../components/AccountList.vue'
import AddRepositoryModal from '../components/AddRepositoryModal.vue'
import ConnectActions from '../components/ConnectActions.vue'
import PullDetailModal from '../components/PullDetailModal.vue'
import PullListPanel from '../components/PullListPanel.vue'
import RepositoryList from '../components/RepositoryList.vue'
import RepositoryPicker from '../components/RepositoryPicker.vue'
import { useGitHubConnection } from '../lib/useGitHubConnection'
import { errorText } from '../lib/pullrequests'
import { invalidatePullRequests, useOverview, usePulls } from '../queries'

const { t } = useI18n()
const overviewQuery = useOverview()
const pullsQuery = usePulls()
const overview = computed(() => overviewQuery.data.value)
const pulls = computed(() => pullsQuery.data.value ?? [])
const loading = computed(() => overviewQuery.isPending.value || pullsQuery.isPending.value)
const loadError = computed(() => errorText(overviewQuery.error.value ?? pullsQuery.error.value, 'load'))
// A read that just ended brought new pull requests.
watch(() => overview.value?.refreshing, (now, before) => { if (before && !now) void invalidatePullRequests() })

const itemId = useQueryParam<string>('item', '')
const choosing = ref('')
const adding = ref(false)

const { busy: connecting, error: connectError, otherAddress, connect } = useGitHubConnection(
  computed(() => overview.value?.public_url),
  (accountId) => { choosing.value = accountId },
)

const inError = computed(() => [...overview.value?.accounts ?? [], ...overview.value?.repositories ?? []]
  .filter((x) => x.last_error_reason).length)
const tabs = computed<EntityTab[]>(() => [
  { key: 'list', label: t('pullrequests.tabList') },
  {
    key: 'repositories',
    label: t('pullrequests.tabRepositories'),
    badges: inError.value ? [{ value: inError.value, badgeClass: 'badge bg-danger-lt text-danger ms-1' }] : [],
  },
])
const requested = useQueryParam<string>('tab', 'list')
const tab = computed({
  get: () => tabs.value.find((x) => x.key === requested.value)?.key ?? 'list',
  set: (key) => { requested.value = key },
})
</script>
