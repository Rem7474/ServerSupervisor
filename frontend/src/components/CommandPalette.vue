<template>
  <div
    ref="dialogRef"
    class="modal modal-blur fade show d-block"
    tabindex="-1"
    role="dialog"
    aria-modal="true"
    :aria-label="t('common.commandPaletteAriaLabel')"
    @click.self="close"
    @keydown.tab="trapFocus"
  >
    <div class="modal-dialog modal-lg modal-dialog-centered modal-dialog-scrollable modal-fullscreen-sm-down">
      <div class="modal-content">
        <div class="modal-header gap-2">
          <div class="input-icon flex-fill">
            <span class="input-icon-addon">
              <IconSearch
                :size="16"
                class="icon"
              />
            </span>
            <input
              ref="inputRef"
              v-model="query"
              type="text"
              class="form-control"
              data-test="palette-input"
              :placeholder="t('common.commandPaletteSearchPlaceholder')"
              autocomplete="off"
              spellcheck="false"
              role="combobox"
              aria-expanded="true"
              aria-autocomplete="list"
              :aria-controls="listboxId"
              :aria-activedescendant="activeOptionId"
              autocapitalize="none"
              autocorrect="off"
              enterkeyhint="search"
            >
          </div>
          <button
            v-if="query.trim()"
            type="button"
            class="btn btn-icon btn-sm btn-ghost-secondary"
            data-test="palette-clear"
            :aria-label="t('common.commandPaletteClearAriaLabel')"
            :title="t('common.commandPaletteClearAriaLabel')"
            @click="clearQuery"
          >
            <IconX
              :size="14"
              class="icon"
            />
          </button>
          <kbd data-test="palette-esc">{{ t('common.commandPaletteEscLabel') }}</kbd>
        </div>
        <div
          :id="listboxId"
          class="modal-body p-0 list-group list-group-flush"
          role="listbox"
          :aria-label="t('common.commandPaletteAriaLabel')"
        >
          <EmptyState
            v-if="!results.length"
            :title="query.trim() ? t('common.commandPaletteNoResultsTitle') : t('common.commandPaletteStartTypingTitle')"
          />
          <div
            v-for="group in groupedResults"
            v-else
            :key="group.key"
            role="group"
            :aria-label="group.label"
          >
            <div class="list-group-header">
              {{ group.label }}
            </div>
            <button
              v-for="result in group.items"
              :id="optionId(result.globalIndex)"
              :key="result.key"
              :ref="(el) => setOptionRef(result.globalIndex, el)"
              type="button"
              role="option"
              :aria-selected="result.globalIndex === activeIndex"
              class="list-group-item list-group-item-action d-flex align-items-center py-2"
              :class="{ active: result.globalIndex === activeIndex }"
              @mouseenter="activeIndex = result.globalIndex"
              @click="selectResult(result)"
            >
              <component
                :is="result.icon"
                :size="16"
                class="icon me-2 text-secondary flex-shrink-0"
              />
              <span class="flex-fill min-w-0 text-truncate">
                <template
                  v-for="(part, i) in highlightParts(result.label, query)"
                  :key="i"
                ><mark v-if="part.matched">{{ part.text }}</mark><template v-else>{{ part.text }}</template></template>
              </span>
              <span
                v-if="result.sublabel"
                class="ms-3 min-w-0 text-truncate text-secondary small"
              >
                <template
                  v-for="(part, i) in highlightParts(result.sublabel, query)"
                  :key="i"
                ><mark v-if="part.matched">{{ part.text }}</mark><template v-else>{{ part.text }}</template></template>
              </span>
            </button>
          </div>
        </div>
        <div
          class="modal-footer d-none d-sm-flex justify-content-between text-secondary small"
          data-test="palette-footer"
        >
          <div class="d-flex align-items-center gap-3">
            <span><kbd>↑</kbd> <kbd>↓</kbd> {{ t('common.commandPaletteHintNavigate') }}</span>
            <span><kbd>↵</kbd> {{ t('common.commandPaletteHintOpen') }}</span>
          </div>
          <span><kbd>{{ t('common.commandPaletteEscLabel') }}</kbd> {{ t('common.commandPaletteHintClose') }}</span>
        </div>
      </div>
    </div>
  </div>
  <div class="modal-backdrop fade show" />
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useId, watch, type ComponentPublicInstance } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconSearch, IconX } from '@tabler/icons-vue'
import { useCommandPalette, paletteGroupLabel, type PaletteResult } from '../composables/useCommandPalette'
import { useModalChrome } from '../composables/useModalChrome'
import { highlightParts } from '../utils/highlightMatch'
import EmptyState from './EmptyState.vue'

const { t } = useI18n()
const { query, activeIndex, results, isOpen, close, selectResult } = useCommandPalette()

const paletteId = useId()
const listboxId = `${paletteId}-listbox`
const inputRef = ref<HTMLInputElement | null>(null)
const dialogRef = ref<HTMLElement | null>(null)
const optionRefs = new Map<number, HTMLButtonElement>()

function optionId(index: number): string {
  return `${paletteId}-option-${index}`
}

const activeOptionId = computed(() => (results.value.length ? optionId(activeIndex.value) : undefined))

function setOptionRef(index: number, el: Element | ComponentPublicInstance | null): void {
  if (el instanceof HTMLButtonElement) {
    optionRefs.set(index, el)
  } else {
    optionRefs.delete(index)
  }
}

function clearQuery(): void {
  query.value = ''
  inputRef.value?.focus()
}

watch(activeIndex, (idx) => {
  void nextTick(() => {
    const el = optionRefs.get(idx)
    if (el && typeof el.scrollIntoView === 'function') {
      el.scrollIntoView({ block: 'nearest' })
    }
  })
})

// Only the scroll lock is missing here — CommandPalette already has its own
// working ESC (a global window listener in useCommandPalette.ts, shared with
// the Ctrl/Cmd+K open shortcut) and its own Tab trap (trapFocus below), both
// correct because this component is mounted fresh per open rather than
// staying mounted and toggling an inner v-if like every other modal in the
// app. Reusing useModalChrome's ESC/focus-trap here would double-fire
// alongside those, so both are switched off.
useModalChrome(dialogRef, () => isOpen.value, { onClose: close, closeOnEsc: false, trapFocus: false })

// Mounted fresh on every open (App.vue renders this v-if="isOpen"), so a
// plain onMounted focus is reliable — unlike a permanently-mounted modal
// toggled by an internal v-if, there's no stale-ref timing to work around.
onMounted(() => inputRef.value?.focus())

// Keeps Tab/Shift+Tab cycling within the palette instead of escaping to the
// page underneath — this modal isn't teleported out of the app tree and has
// no backdrop-level focus trap, so without this a keyboard-only user could
// tab straight past it into the dimmed navbar/host table behind it.
function trapFocus(e: KeyboardEvent): void {
  const root = dialogRef.value
  if (!root) return
  const focusable = Array.from(
    root.querySelectorAll<HTMLElement>('input, button:not([disabled])')
  )
  if (!focusable.length) return
  const first = focusable[0]
  const last = focusable[focusable.length - 1]
  if (e.shiftKey && document.activeElement === first) {
    e.preventDefault()
    last.focus()
  } else if (!e.shiftKey && document.activeElement === last) {
    e.preventDefault()
    first.focus()
  }
}

interface DisplayResult extends PaletteResult {
  globalIndex: number
}

const groupedResults = computed(() => {
  const groups: { key: string; label: string; items: DisplayResult[] }[] = []
  results.value.forEach((result, globalIndex) => {
    let group = groups.find((g) => g.key === result.group)
    if (!group) {
      group = { key: result.group, label: t(paletteGroupLabel(result)), items: [] }
      groups.push(group)
    }
    group.items.push({ ...result, globalIndex })
  })
  return groups
})
</script>
