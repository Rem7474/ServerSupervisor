<template>
  <div>
    <div
      v-if="error"
      class="alert alert-danger"
      role="alert"
    >
      {{ error }}
    </div>
    <LoadingSkeleton
      v-if="isPending"
      variant="list"
    />
    <template v-else-if="loaded">
      <div class="d-flex justify-content-end mb-3">
        <router-link
          :to="watchRoute"
          class="btn"
          data-test="open-watch"
        >
          {{ t('vulnwatch.openWatch') }}
        </router-link>
      </div>
      <VulnList
        :items="lines"
        :filtered="false"
        :now="now"
        @open="show"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { useHostVuln } from '../lib/useHostVuln'
import VulnList from './VulnList.vue'

const props = defineProps<{ hostId: string }>()

const { t } = useI18n()
const router = useRouter()
const { lines, watchRoute, isPending, loaded, error, now } = useHostVuln(() => props.hostId)

function show(id: number): void {
  void router.push({ path: '/security/watch', query: { item: String(id) } })
}
</script>
