<!-- Button opening a Tabler dropdown. The menu is placed in the page body, so that
     a table that scrolls or clips its content never cuts it. -->
<template>
  <button
    ref="triggerRef"
    type="button"
    v-bind="$attrs"
    aria-haspopup="menu"
    :aria-expanded="open"
    @click="open = !open"
  >
    <slot name="trigger" />
  </button>
  <Teleport to="body">
    <div
      v-if="open"
      ref="menuRef"
      class="dropdown-menu show position-fixed shadow"
      role="menu"
      :style="position"
      @click="open = false"
      @keydown.down.prevent="move(1)"
      @keydown.up.prevent="move(-1)"
    >
      <slot />
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { nextTick, onUnmounted, ref, watch } from 'vue'
import { useModalChrome } from '../../composables/useModalChrome'

defineOptions({ inheritAttrs: false })

const MARGIN = 8
// Over the fixed bars and the dialogs, which Tabler puts above its dropdowns.
const Z_INDEX = '1060'

const open = ref(false)
const triggerRef = ref<HTMLButtonElement | null>(null)
const menuRef = ref<HTMLElement | null>(null)
const position = ref<Record<string, string>>({})

useModalChrome(menuRef, open, {
  onClose: () => { open.value = false },
  lockScroll: false,
  autoFocus: 'first',
})

function place(): void {
  if (!triggerRef.value || !menuRef.value) return
  const trigger = triggerRef.value.getBoundingClientRect()
  const height = menuRef.value.offsetHeight
  const below = trigger.bottom + height + MARGIN <= window.innerHeight
  position.value = {
    top: `${Math.max(MARGIN, below ? trigger.bottom : trigger.top - height)}px`,
    left: 'auto',
    zIndex: Z_INDEX,
    right: `${Math.max(MARGIN, document.documentElement.clientWidth - trigger.right)}px`,
  }
}

function move(step: number): void {
  const items = Array.from(menuRef.value?.querySelectorAll<HTMLElement>('.dropdown-item:not(:disabled)') ?? [])
  const index = items.indexOf(document.activeElement as HTMLElement)
  items[(index + step + items.length) % items.length]?.focus()
}

function closeOnOutsideClick(event: MouseEvent): void {
  const target = event.target as Node
  if (!menuRef.value?.contains(target) && !triggerRef.value?.contains(target)) open.value = false
}
// The menu does not follow the page: it closes as soon as something scrolls.
function close(): void {
  open.value = false
}
function unlisten(): void {
  document.removeEventListener('click', closeOnOutsideClick, true)
  window.removeEventListener('scroll', close, true)
  window.removeEventListener('resize', close)
}
watch(open, async (isOpen) => {
  unlisten()
  if (!isOpen) return
  await nextTick()
  place()
  document.addEventListener('click', closeOnOutsideClick, true)
  window.addEventListener('scroll', close, true)
  window.addEventListener('resize', close)
})
onUnmounted(unlisten)
</script>
