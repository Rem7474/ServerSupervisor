<template>
  <PageLayout
    :title="name || t('inventory.title')"
    :parent="{ label: t('inventory.title'), to: '/inventory' }"
  >
    <InventoryTargetPanel
      :target-id="id"
      @loaded="name = $event"
    />
  </PageLayout>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import PageLayout from '../../../shared/ui/PageLayout.vue'
import InventoryTargetPanel from '../components/InventoryTargetPanel.vue'

const { t } = useI18n()
const route = useRoute()
const id = computed(() => String(route.params.id))
const name = ref('')
</script>
