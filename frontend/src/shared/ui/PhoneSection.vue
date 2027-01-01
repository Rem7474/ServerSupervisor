<!-- A titled card. On a phone its header folds and unfolds the content; from 768 px it is always open. -->
<template>
  <div class="card">
    <component
      :is="isPhone ? 'button' : 'div'"
      class="card-header w-100 text-start gap-2"
      :class="{ 'bg-transparent text-reset border-start-0 border-end-0 border-top-0': isPhone, 'border-bottom-0': isPhone && !shown }"
      :type="isPhone ? 'button' : undefined"
      :aria-expanded="isPhone ? shown : undefined"
      data-test="section-header"
      @click="isPhone && (open = !shown)"
    >
      <slot name="header" />
      <component
        :is="shown ? IconChevronUp : IconChevronDown"
        v-if="isPhone"
        :size="20"
        class="icon ms-auto flex-shrink-0 text-secondary"
      />
      <span
        v-else-if="$slots.actions"
        class="ms-auto"
      ><slot name="actions" /></span>
    </component>
    <!-- v-show, not v-if: what was typed stays when the section is folded. -->
    <div v-show="!isPhone || shown">
      <slot />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { IconChevronDown, IconChevronUp } from '@tabler/icons-vue'
import { useMediaQuery } from '../../composables/useMediaQuery'

const props = defineProps<{
  /** Open until the person folds it. */
  startOpen?: boolean
}>()

const isPhone = useMediaQuery('(max-width: 767.98px)')
const open = ref<boolean | null>(null)
const shown = computed(() => open.value ?? props.startOpen)
</script>
