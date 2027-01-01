<template>
  <div
    v-if="packages.length > 0"
    class="mb-3"
  >
    <div class="d-flex align-items-center justify-content-between mb-2">
      <span class="small fw-semibold text-secondary">
        {{ t('apt.pendingPackages') }}
        <span class="badge bg-warning-lt text-warning ms-1">
          {{ packages.length }}
        </span>
      </span>
      <button
        v-if="packages.length > previewCount"
        type="button"
        class="btn btn-link btn-sm p-0 small text-secondary"
        @click="showAll = !showAll"
      >
        {{ showAll ? t('apt.collapse') : t('apt.seeAllWithCount', { count: packages.length }) }}
      </button>
    </div>
    <div class="row row-cols-1 row-cols-md-2 row-cols-xl-3 g-1">
      <div
        v-for="pkg in visiblePackages"
        :key="pkg"
      >
        <code
          class="col small text-body"
          data-test="apt-package"
          :title="pkg"
        >{{ pkg }}</code>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = withDefaults(defineProps<{
  packages: string[]
  previewCount?: number
}>(), {
  previewCount: 15,
})

const showAll = ref(false)

const visiblePackages = computed(() =>
  showAll.value ? props.packages : props.packages.slice(0, props.previewCount),
)
</script>
