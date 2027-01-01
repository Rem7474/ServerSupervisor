<!-- What is going on with a host, as badges: meant for a flex row that wraps. -->
<template>
  <router-link
    v-if="problemCount"
    :to="`/hosts/${hostId}?tab=apt`"
    class="badge bg-warning-lt text-warning flex-shrink-0 text-decoration-none order-1 order-lg-0"
    data-test="apt-repositories-badge"
  >
    {{ t('apt.repositories.badge', { count: problemCount }, problemCount) }}
  </router-link>
  <span
    v-if="activeCommand"
    class="badge bg-primary-lt text-primary d-inline-flex align-items-center gap-1 flex-shrink-0 order-1 order-lg-0"
  >
    <span
      class="spinner-border spinner-border-sm"
      role="status"
    />
    {{ aptCommandLabel(activeCommand.action) }} — {{ statusLabel(activeCommand.status) }}
  </span>
  <span
    v-else-if="enriching"
    class="badge bg-secondary-lt text-secondary d-inline-flex align-items-center gap-1 flex-shrink-0 order-1 order-lg-0"
    :title="t('apt.refreshingDataTooltip')"
  >
    <span
      class="spinner-border spinner-border-sm"
      role="status"
    />
    {{ t('apt.refreshingData') }}
  </span>
  <span
    v-if="uuStatus?.installed"
    class="badge flex-shrink-0 order-1 order-lg-0"
    :class="uuStatus.enabled ? 'bg-success-lt text-success' : 'bg-secondary-lt text-secondary'"
    :title="t('apt.autoUpdatesTooltip')"
  >
    {{ uuStatus.enabled ? t('apt.autoUpdatesEnabledBadge') : t('apt.autoUpdatesDisabledBadge') }}
  </span>
  <span
    v-if="rebootRequired"
    class="badge bg-warning-lt text-warning flex-shrink-0 order-1 order-lg-0"
    :title="t('apt.rebootRequiredTooltip')"
  >
    {{ t('apt.rebootRequired') }}
  </span>
  <span
    v-if="agentOutdated"
    class="badge bg-primary-lt text-primary flex-shrink-0 order-1 order-lg-0"
    :title="t('apt.agentOutdatedTooltip', { version: agentVersion || '?', latest: latestAgentVersion })"
  >
    {{ t('apt.filterOutdatedAgent') }}
  </span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { aptCommandLabel } from '../../utils/aptRepositories'
import { getExecutionStateLabel as statusLabel } from '../../utils/statusClasses'
import type { UnattendedUpgradesDB } from '../../types/ws'

defineProps<{
  hostId: string
  agentVersion?: string
  latestAgentVersion?: string
  agentOutdated?: boolean
  problemCount: number
  activeCommand?: { action?: string, status?: string }
  enriching?: boolean
  rebootRequired?: boolean
  /** Shows whether automatic updates are on, when they are installed. */
  uuStatus?: UnattendedUpgradesDB
}>()

const { t } = useI18n()
</script>
