<template>
  <!-- mousedown.prevent on the bar (not click) keeps the focus, and so the soft
       keyboard, where it is: a button that takes focus dismisses the keyboard
       on every tap. -->
  <div
    class="console-touch-bar"
    @mousedown.prevent
  >
    <button
      type="button"
      class="btn btn-sm btn-ghost-secondary"
      :disabled="disabled"
      :title="t('proxmox.escapeLabel')"
      @click="emit('press', 'escape')"
    >
      {{ t('proxmox.escapeLabel') }}
    </button>
    <button
      type="button"
      class="btn btn-sm btn-ghost-secondary"
      :disabled="disabled"
      :title="t('proxmox.tabTooltip')"
      @click="emit('press', 'tab')"
    >
      Tab
    </button>
    <button
      type="button"
      :class="ctrlArmed ? 'btn btn-sm btn-primary' : 'btn btn-sm btn-ghost-secondary'"
      :disabled="disabled"
      :title="t('proxmox.ctrlKeyTooltip')"
      :aria-pressed="ctrlArmed"
      @click="emit('press', 'ctrl')"
    >
      Ctrl
    </button>
    <button
      type="button"
      class="btn btn-sm btn-ghost-secondary"
      :disabled="disabled"
      :title="t('proxmox.interruptTooltip')"
      @click="emit('press', 'interrupt')"
    >
      ^C
    </button>
    <slot name="first-row-end" />
    <button
      v-for="arrow in arrows"
      :key="arrow.key"
      type="button"
      class="btn btn-icon btn-sm btn-ghost-secondary"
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
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconArrowDown, IconArrowLeft, IconArrowRight, IconArrowUp } from '@tabler/icons-vue'
import type { TerminalKey } from '../../types/terminalKey'

// The keys a phone keyboard lacks, shared by the two Proxmox consoles.
defineProps<{ disabled: boolean; ctrlArmed: boolean }>()

const emit = defineEmits<{
  (e: 'press', key: TerminalKey): void
}>()

const { t } = useI18n()

const arrows = [
  { key: 'left', icon: IconArrowLeft, label: 'proxmox.leftArrowTooltip' },
  { key: 'up', icon: IconArrowUp, label: 'proxmox.upArrowTooltip' },
  { key: 'down', icon: IconArrowDown, label: 'proxmox.downArrowTooltip' },
  { key: 'right', icon: IconArrowRight, label: 'proxmox.rightArrowTooltip' },
] as const
</script>

<style scoped>
/* Two rows of five on a narrow screen or in the desktop side panel, one row of
   ten on a phone held sideways. */
.console-touch-bar {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 0.25rem;
  padding: 0.375rem 0.5rem;
  background: var(--ss-panel-solid);
  border-top: 1px solid var(--tblr-border-color);
}

.console-touch-bar > .btn,
.console-touch-bar > :deep(.btn) {
  width: 100%;
  min-width: 0;
  min-height: 2.75rem;
  padding-inline: 0;
}

@media (min-width: 576px) and (max-width: 991.98px) {
  .console-touch-bar {
    grid-template-columns: repeat(10, minmax(0, 1fr));
  }
}

/* Only worth the vertical space where the keys are actually missing: a
   desktop pointer means a physical keyboard with real Ctrl/Esc/Tab/arrows.
   Width alone isn't the test — a tablet in landscape is wide and still has
   no Ctrl key. */
@media (min-width: 992px) and (pointer: fine) {
  .console-touch-bar {
    display: none;
  }
}
</style>
