<template>
  <div>
    <div class="page-header mb-4">
      <div class="page-pretitle">
        <router-link
          to="/"
          class="text-decoration-none"
        >
          {{ t('nav.sections.control.items.dashboard') }}
        </router-link>
        <span class="text-muted mx-1">/</span>
        <span>{{ t('settings.pageTitle') }}</span>
      </div>
      <h1 class="page-title">
        {{ t('settings.pageTitle') }}
      </h1>
    </div>

    <div class="row">
      <!-- Sidebar navigation -->
      <div class="col-12 col-md-3 mb-4 mb-md-0">
        <!-- A phone has no room for the list above the content. -->
        <select
          v-model="tab"
          class="form-select form-select-lg d-md-none"
          :aria-label="t('settings.pageTitle')"
        >
          <option
            v-for="tabItem in SETTINGS_TABS"
            :key="tabItem.key"
            :value="tabItem.key"
          >
            {{ tabItem.label }}
          </option>
          <optgroup :label="t('settings.dangerZone')">
            <option value="maintenance">
              {{ t('settings.tabs.maintenance') }}
            </option>
          </optgroup>
        </select>
        <div class="list-group mb-3 d-none d-md-flex">
          <button
            v-for="tabItem in SETTINGS_TABS"
            :key="tabItem.key"
            type="button"
            class="list-group-item list-group-item-action d-flex align-items-center gap-2"
            :class="{ active: tab === tabItem.key }"
            @click="tab = tabItem.key"
          >
            <component
              :is="tabItem.icon"
              :size="16"
              class="icon"
            />
            {{ tabItem.label }}
          </button>
        </div>

        <!-- Danger zone: visually isolated so destructive maintenance actions
             aren't one indistinguishable tab among six equally-weighted ones. -->
        <div class="text-danger small fw-medium mb-1 px-1 d-none d-md-block">
          {{ t('settings.dangerZone') }}
        </div>
        <div class="list-group border-danger d-none d-md-flex">
          <button
            type="button"
            class="list-group-item list-group-item-action d-flex align-items-center gap-2 text-danger"
            :class="{ active: tab === 'maintenance' }"
            @click="tab = 'maintenance'"
          >
            <IconAlertTriangle
              :size="16"
              class="icon"
            />
            {{ t('settings.tabs.maintenance') }}
          </button>
        </div>
      </div>

      <!-- Content -->
      <div class="col-12 col-md-9">
        <!-- General -->
        <div
          v-show="tab === 'general'"
          class="row row-cards"
        >
          <div class="col-lg-6">
            <SettingsSystemInfoCard :settings="settings" />
          </div>
          <div class="col-lg-6">
            <SettingsDatabaseCard
              :db-status="dbStatus"
              :format-number="formatNumber"
            />
          </div>
        </div>

        <!-- Notifications -->
        <div v-show="tab === 'notifications'">
          <SettingsSmtpCard
            :form="form"
            :auth-is-admin="can('settings.manage')"
            :show-smtp-pass="showSmtpPass"
            :smtp-pass-configured="settings.smtpPassConfigured"
            :saving-smtp="savingSmtp"
            :smtp-save-msg="smtpSaveMsg"
            :smtp-save-ok="smtpSaveOk"
            :testing-smtp="testingSmtp"
            :smtp-test-message="smtpTestMessage"
            :smtp-test-success="smtpTestSuccess"
            @update:show-smtp-pass="showSmtpPass = $event"
            @save="saveSmtp"
            @test="testSmtp"
          />
          <div class="mt-4">
            <SettingsNotificationsCard
              :form="form"
              :auth-is-admin="can('settings.manage')"
              :show-git-hub-token="showGitHubToken"
              :github-token-configured="settings.githubTokenConfigured"
              :saving-notif="savingNotif"
              :notif-save-msg="notifSaveMsg"
              :notif-save-ok="notifSaveOk"
              :testing-ntfy="testingNtfy"
              :ntfy-test-message="ntfyTestMessage"
              :ntfy-test-success="ntfyTestSuccess"
              @update:show-github-token="showGitHubToken = $event"
              @save="saveNotifications"
              @test="testNtfy"
            />
          </div>
          <div class="mt-4">
            <SettingsChatWebhooksCard
              :urls="chatWebhooks.urls"
              :configured="{ slack: settings.slackWebhookConfigured, teams: settings.teamsWebhookConfigured, discord: settings.discordWebhookConfigured }"
              :testing="chatWebhooks.testing"
              :auth-is-admin="can('settings.manage')"
              :saving="chatWebhooks.saving.value"
              :save-msg="chatWebhooks.saveMsg.value"
              :save-ok="chatWebhooks.saveOk.value"
              :test-msg="chatWebhooks.testMsg.value"
              :test-ok="chatWebhooks.testOk.value"
              @update:url="(p, v) => { chatWebhooks.urls[p] = v }"
              @save="chatWebhooks.save"
              @test="chatWebhooks.test"
            />
          </div>
        </div>

        <!-- Integrations -->
        <div v-show="tab === 'integrations'">
          <component
            :is="card.component"
            v-for="card in integrations"
            :key="card.key"
            v-bind="card.props"
          />
        </div>

        <!-- Host groups -->
        <div v-show="tab === 'hostGroups'">
          <SettingsHostGroupsCard :auth-is-admin="can('hosts.groups')" />
        </div>

        <!-- Logs -->
        <div v-show="tab === 'logs'">
          <SettingsLogsCard :auth-is-admin="can('settings.manage')" />
        </div>

        <!-- Retention -->
        <div v-show="tab === 'retention'">
          <SettingsRetentionCard
            :form="form"
            :audit-categories="settings.auditCategories"
            :auth-is-admin="can('settings.manage')"
            :saving-retention="savingRetention"
            :retention-save-msg="retentionSaveMsg"
            :retention-save-ok="retentionSaveOk"
            @save="saveRetention"
          />
        </div>

        <!-- Threat detection -->
        <div v-show="tab === 'threats'">
          <SettingsThreatDetectionCard
            v-model:form="form"
            :auth-is-admin="can('settings.manage')"
            :saving-threat-detection="savingThreatDetection"
            :threat-detection-save-msg="threatDetectionSaveMsg"
            :threat-detection-save-ok="threatDetectionSaveOk"
            @save="saveThreatDetection"
          />
        </div>

        <!-- Advanced configuration (Docker/system env vars, server/logging/
             network/database/auth/oidc/integrations — categories with no
             dedicated card above; see SettingsAdvancedConfigCard.vue's own
             comment on why notifications/retention/threats stay out) -->
        <div v-show="tab === 'advanced'">
          <SettingsAdvancedConfigCard />
        </div>

        <!-- Maintenance -->
        <div v-show="tab === 'maintenance'">
          <SettingsMaintenanceCard
            :settings="settings"
            :cleaning-metrics="cleaningMetrics"
            :clean-message="cleanMessage"
            :clean-success="cleanSuccess"
            :cleaning-audit-logs="cleaningAuditLogs"
            :audit-clean-message="auditCleanMessage"
            :audit-clean-success="auditCleanSuccess"
            @clean-metrics="cleanMetrics"
            @clean-audit="cleanAuditLogs"
          />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  IconAdjustments, IconAlertTriangle, IconBell, IconBrandDocker, IconDatabase, IconFileText, IconPlugConnected, IconShieldSearch, IconTags,
} from '@tabler/icons-vue'
import SettingsAdvancedConfigCard from '../components/settings/SettingsAdvancedConfigCard.vue'
import SettingsDatabaseCard from '../components/settings/SettingsDatabaseCard.vue'
import SettingsMaintenanceCard from '../components/settings/SettingsMaintenanceCard.vue'
import SettingsNotificationsCard from '../components/settings/SettingsNotificationsCard.vue'
import SettingsRetentionCard from '../components/settings/SettingsRetentionCard.vue'
import SettingsSmtpCard from '../components/settings/SettingsSmtpCard.vue'
import SettingsThreatDetectionCard from '../components/settings/SettingsThreatDetectionCard.vue'
import SettingsSystemInfoCard from '../components/settings/SettingsSystemInfoCard.vue'
import SettingsProxmoxCard from '../components/settings/SettingsProxmoxCard.vue'
import SettingsNPMCard from '../components/settings/SettingsNPMCard.vue'
import SettingsRegistryCredentialsCard from '../components/settings/SettingsRegistryCredentialsCard.vue'
import SettingsLogsCard from '../components/settings/SettingsLogsCard.vue'
import SettingsHostGroupsCard from '../components/settings/SettingsHostGroupsCard.vue'
import SettingsChatWebhooksCard from '../components/settings/SettingsChatWebhooksCard.vue'
import { useSettings } from '../composables/useSettings'
import { useChatWebhooks } from '../composables/useChatWebhooks'
import { can } from '../shared/auth'
import { moduleSettingsSections, placed } from '../app/registry'

const { t } = useI18n()

const SETTINGS_TABS = computed(() => [
  { key: 'general', label: t('settings.tabs.general'), icon: IconAdjustments },
  { key: 'notifications', label: t('settings.tabs.notifications'), icon: IconBell },
  { key: 'integrations', label: t('settings.tabs.integrations'), icon: IconPlugConnected },
  { key: 'hostGroups', label: t('settings.tabs.hostGroups'), icon: IconTags },
  { key: 'logs', label: t('settings.tabs.logs'), icon: IconFileText },
  { key: 'retention', label: t('settings.tabs.retention'), icon: IconDatabase },
  { key: 'threats', label: t('settings.tabs.threats'), icon: IconShieldSearch },
  { key: 'advanced', label: t('settings.tabs.advanced'), icon: IconBrandDocker },
])

const {
  tab,
  settings,
  dbStatus,
  form,
  showSmtpPass,
  showGitHubToken,
  savingSmtp,
  smtpSaveMsg,
  smtpSaveOk,
  testingSmtp,
  smtpTestMessage,
  smtpTestSuccess,
  savingNotif,
  notifSaveMsg,
  notifSaveOk,
  testingNtfy,
  ntfyTestMessage,
  ntfyTestSuccess,
  savingRetention,
  retentionSaveMsg,
  retentionSaveOk,
  savingThreatDetection,
  threatDetectionSaveMsg,
  threatDetectionSaveOk,
  cleaningMetrics,
  cleanMessage,
  cleanSuccess,
  cleaningAuditLogs,
  auditCleanMessage,
  auditCleanSuccess,
  formatNumber,
  saveSmtp,
  saveNotifications,
  saveRetention,
  saveThreatDetection,
  testSmtp,
  testNtfy,
  cleanMetrics,
  cleanAuditLogs,
  fetchSettings,
} = useSettings()

const chatWebhooks = useChatWebhooks(fetchSettings)

const integrations = computed(() => placed<{ key: string; component: Component; props?: { authIsAdmin: boolean } }>([
  { order: 10, entry: { key: 'proxmox', component: SettingsProxmoxCard, props: { authIsAdmin: can('proxmox.connections') } } },
  { order: 20, entry: { key: 'npm', component: SettingsNPMCard, props: { authIsAdmin: can('npm.manage') } } },
  { order: 30, entry: { key: 'registries', component: SettingsRegistryCredentialsCard, props: { authIsAdmin: can('settings.manage') } } },
  ...moduleSettingsSections
    .filter((s) => s.tab === tab.value && (!s.action || can(s.action)))
    .map(({ order, key, component }) => ({ order, entry: { key, component } })),
]))
</script>
