<template>
  <div>
    <div class="page-header d-print-none mb-4">
      <router-link
        to="/inventory"
        class="text-decoration-none small"
      >
        <IconArrowLeft
          :size="14"
          class="icon"
        />
        {{ t('inventory.title') }}
      </router-link>
      <h1 class="page-title text-break">
        {{ name || t('inventory.title') }}
      </h1>
    </div>
    <InventoryTargetPanel
      :target-id="id"
      @loaded="name = $event"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { IconArrowLeft } from '@tabler/icons-vue'
import InventoryTargetPanel from '../components/inventory/InventoryTargetPanel.vue'

const { t } = useI18n()
const route = useRoute()
const id = computed(() => String(route.params.id))
const name = ref('')
</script>
