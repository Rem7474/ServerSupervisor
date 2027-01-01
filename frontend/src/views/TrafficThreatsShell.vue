<template>
  <div>
    <PageHeader
      class="mb-3 mb-md-4"
      :title="mode === 'threats' ? t('security.threatsPageTitle') : t('security.trafficPageTitle')"
      :crumbs="[{ label: t('nav.sections.control.items.dashboard'), to: '/' }, { label: mode === 'threats' ? t('security.threatsPageTitle') : t('security.trafficPageTitle') }]"
      :subtitle="mode === 'threats' ? t('security.threatsPageDescription') : t('security.trafficPageDescription')"
    >
      <template #toolbar>
        <div
          class="btn-group"
          role="group"
          :aria-label="t('security.modeToggleAriaLabel')"
        >
          <router-link
            to="/traffic"
            class="btn"
            :class="mode === 'overview' ? 'btn-primary' : ''"
          >
            {{ t('security.overviewModeButton') }}
          </router-link>
          <router-link
            to="/security/threats"
            class="btn"
            :class="mode === 'threats' ? 'btn-primary' : ''"
          >
            {{ t('security.threatsModeButton') }}
          </router-link>
        </div>
      </template>
    </PageHeader>

    <TrafficOverviewPanel v-if="mode === 'overview'" />
    <ThreatsPanel v-else />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import PageHeader from '../shared/ui/PageHeader.vue'
import TrafficOverviewPanel from '../components/security/TrafficOverviewPanel.vue'
import ThreatsPanel from '../components/security/ThreatsPanel.vue'

const route = useRoute()
const { t } = useI18n()
const mode = computed(() => (route.path === '/security/threats' ? 'threats' : 'overview'))
</script>
