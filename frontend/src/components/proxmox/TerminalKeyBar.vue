<template>
  <!-- mousedown.prevent on the bar (not click) keeps the focus, and so the soft
       keyboard, where it is: a button that takes focus dismisses the keyboard
       on every tap. -->
  <div
    v-if="!hasKeyboard"
    class="d-flex flex-column flex-md-row flex-lg-column gap-1 p-2 border-top"
    @mousedown.prevent
  >
    <div class="btn-group w-100">
      <button
        type="button"
        class="btn px-1"
        :disabled="disabled"
        :title="t('proxmox.escapeLabel')"
        @click="emit('press', 'escape')"
      >
        {{ t('proxmox.escapeLabel') }}
      </button>
      <button
        type="button"
        class="btn px-1"
        :disabled="disabled"
        :title="t('proxmox.tabTooltip')"
        @click="emit('press', 'tab')"
      >
        Tab
      </button>
      <button
        type="button"
        :class="ctrlArmed ? 'btn btn-primary px-1' : 'btn px-1'"
        :disabled="disabled"
        :title="t('proxmox.ctrlKeyTooltip')"
        :aria-pressed="ctrlArmed"
        @click="emit('press', 'ctrl')"
      >
        Ctrl
      </button>
      <button
        type="button"
        class="btn px-1"
        :disabled="disabled"
        :title="t('proxmox.interruptTooltip')"
        @click="emit('press', 'interrupt')"
      >
        ^C
      </button>
      <slot name="first-row-end" />
    </div>
    <div class="btn-group w-100">
      <button
        v-for="arrow in arrows"
        :key="arrow.key"
        type="button"
        class="btn btn-icon"
        :disabled="disabled"
        :title="t(arrow.label)"
        :aria-label="t(arrow.label)"
        @click="emit('press', arrow.key)"
      >
        <component
          :is="arrow.icon"
          :size="16"
          class="icon"
        />
      </button>
      <slot name="second-row-end" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '../../composables/useMediaQuery'
import { IconArrowDown, IconArrowLeft, IconArrowRight, IconArrowUp } from '@tabler/icons-vue'
import type { TerminalKey } from '../../types/terminalKey'

// The keys a phone keyboard lacks, shared by the two Proxmox consoles.
defineProps<{ disabled: boolean; ctrlArmed: boolean }>()

const emit = defineEmits<{
  (e: 'press', key: TerminalKey): void
}>()

const { t } = useI18n()

// A desktop pointer means a physical keyboard. Width alone is not the test: a
// tablet in landscape is wide and still has no Ctrl key.
const hasKeyboard = useMediaQuery('(min-width: 992px) and (pointer: fine)')

const arrows = [
  { key: 'left', icon: IconArrowLeft, label: 'proxmox.leftArrowTooltip' },
  { key: 'up', icon: IconArrowUp, label: 'proxmox.upArrowTooltip' },
  { key: 'down', icon: IconArrowDown, label: 'proxmox.downArrowTooltip' },
  { key: 'right', icon: IconArrowRight, label: 'proxmox.rightArrowTooltip' },
] as const
</script>
