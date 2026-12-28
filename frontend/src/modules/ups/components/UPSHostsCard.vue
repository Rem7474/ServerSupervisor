<template>
  <div class="card">
    <div class="card-header d-flex flex-wrap gap-2">
      <h3 class="card-title me-auto">
        {{ t('ups.hostsTitle') }}
      </h3>
      <button
        v-if="can('ups.manage') && !editing"
        type="button"
        class="btn btn-sm btn-ghost-secondary"
        data-test="edit-hosts"
        @click="start"
      >
        <IconPencil
          :size="14"
          class="icon me-1"
        />
        {{ t('ups.edit') }}
      </button>
    </div>
    <form
      v-if="editing"
      class="card-body"
      @submit.prevent="save"
    >
      <p class="text-secondary small">
        {{ t('ups.hostsHint') }}
      </p>
      <LoadingSkeleton
        v-if="store.loading && !store.hosts.length"
        variant="list"
      />
      <fieldset v-else>
        <legend class="visually-hidden">
          {{ t('ups.hostsTitle') }}
        </legend>
        <label
          v-for="h in store.hosts"
          :key="h.id"
          class="form-check py-1 mb-0"
        >
          <input
            v-model="selected"
            class="form-check-input"
            type="checkbox"
            :value="h.id"
          >
          <span class="form-check-label">{{ h.name || h.hostname }}</span>
        </label>
      </fieldset>
      <div
        v-if="error"
        class="alert alert-danger mt-3"
        role="alert"
      >
        {{ error }}
      </div>
      <div class="d-flex gap-2 mt-3">
        <button
          type="submit"
          class="btn btn-primary"
          :disabled="setHosts.isPending.value"
        >
          {{ t('common.save') }}
        </button>
        <button
          type="button"
          class="btn"
          @click="editing = false"
        >
          {{ t('common.cancel') }}
        </button>
      </div>
    </form>
    <div
      v-else-if="ups.hosts.length"
      class="list-group list-group-flush"
    >
      <router-link
        v-for="h in ups.hosts"
        :key="h.id"
        :to="`/hosts/${h.id}`"
        class="list-group-item list-group-item-action d-flex align-items-center gap-2"
      >
        <span class="me-auto text-break">{{ h.name }}</span>
        <span :class="getEntityStateClass(h.status)">{{ getEntityStateLabel(h.status) }}</span>
      </router-link>
    </div>
    <div
      v-else
      class="card-body text-secondary"
    >
      {{ t('ups.noHosts') }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPencil } from '@tabler/icons-vue'
import LoadingSkeleton from '../../../components/LoadingSkeleton.vue'
import { can } from '../../../shared/auth'
import { useHostsStore } from '../../../stores/hosts'
import type { UPS } from '../../../types/generated'
import { getEntityStateClass, getEntityStateLabel } from '../../../utils/statusClasses'
import { failure } from '../lib/ups'
import { useUPSWrites } from '../queries'

const props = defineProps<{ ups: UPS }>()
const { t } = useI18n()
const store = useHostsStore()
const { setHosts } = useUPSWrites()
const editing = ref(false)
const selected = ref<string[]>([])
const error = ref('')

function start(): void {
  selected.value = props.ups.hosts.map((h) => h.id)
  error.value = ''
  editing.value = true
  void store.fetchHosts()
}

async function save(): Promise<void> {
  error.value = ''
  try {
    await setHosts.mutateAsync({ id: props.ups.id, hostIds: selected.value })
    editing.value = false
  } catch (e: unknown) {
    error.value = failure(e, 'ups.actionError')
  }
}
</script>
