<template>
  <MCPAccessCard
    v-if="shown"
    own
    class="mt-3"
  />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useAuthStore } from '../../../stores/auth'
import { useAccess } from '../queries'
import MCPAccessCard from './MCPAccessCard.vue'

const auth = useAuthStore()
const { data } = useAccess()

/** Nothing to show to an account that can neither give an access nor remove one. */
const shown = computed(() => !!data.value?.enabled
  && (data.value.can_authorize || data.value.grants.some((g) => g.username === auth.username)))
</script>
