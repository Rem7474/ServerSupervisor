<template>
  <div>
    <div :class="{ 'card-header': cardHeader }">
      <div class="ui-tabs-row">
        <ul
          ref="stripRef"
          role="tablist"
          class="nav nav-tabs flex-nowrap overflow-x-auto ui-entity-tabs"
          :class="[cardHeader ? 'card-header-tabs' : navMarginClass, navClass, { 'has-more': moreToRight }]"
          @scroll.passive="measure"
          @touchmove.passive="stripMoved = true"
          @wheel.passive="stripMoved = true"
        >
          <li
            v-for="(t, idx) in tabs"
            :key="t.key"
            role="presentation"
            class="nav-item flex-shrink-0"
          >
            <button
              :id="tabId(t.key)"
              :ref="(el) => setTabButtonRef(t.key, el)"
              type="button"
              role="tab"
              class="nav-link text-nowrap"
              :class="{ active: modelValue === t.key }"
              :aria-selected="modelValue === t.key"
              :aria-controls="panelId(t.key)"
              :tabindex="modelValue === t.key ? 0 : -1"
              @click="emit('update:modelValue', t.key)"
              @keydown="onTabKeydown($event, idx)"
            >
              {{ t.label }}
              <span
                v-for="(b, i) in t.badges"
                :key="i"
                :class="b.badgeClass || 'badge bg-secondary-lt text-secondary ms-1'"
              >{{ b.value }}</span>
            </button>
          </li>
        </ul>
        <div
          v-if="overflowing"
          ref="listRef"
          class="ui-tabs-all d-lg-none"
        >
          <button
            type="button"
            class="btn btn-icon btn-ghost-secondary"
            :aria-label="translate('common.allTabs')"
            :title="translate('common.allTabs')"
            aria-haspopup="menu"
            :aria-expanded="listOpen"
            @click="listOpen = !listOpen"
          >
            <IconLayoutList
              :size="16"
              class="icon"
            />
          </button>
          <div
            v-if="listOpen"
            class="dropdown-menu dropdown-menu-end show ui-tabs-menu"
            role="menu"
          >
            <button
              v-for="tab in tabs"
              :key="tab.key"
              type="button"
              role="menuitem"
              class="dropdown-item d-flex justify-content-between gap-3"
              :class="{ active: modelValue === tab.key }"
              :aria-current="modelValue === tab.key ? 'true' : undefined"
              @click="choose(tab.key)"
            >
              <span>{{ tab.label }}</span>
              <span class="d-flex gap-1">
                <span
                  v-for="(b, i) in tab.badges"
                  :key="i"
                  :class="b.badgeClass || 'badge bg-secondary-lt text-secondary'"
                >{{ b.value }}</span>
              </span>
            </button>
          </div>
        </div>
      </div>
    </div>
    <div
      v-for="t in tabs"
      v-show="modelValue === t.key"
      :id="panelId(t.key)"
      :key="t.key"
      role="tabpanel"
      :aria-labelledby="tabId(t.key)"
    >
      <slot
        v-if="!t.lazy || visited.has(t.key)"
        :name="t.key"
        :active="modelValue === t.key"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref, useId, watch, type ComponentPublicInstance } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconLayoutList } from '@tabler/icons-vue'
import { useModalChrome } from '../composables/useModalChrome'

export interface EntityTabBadge {
  value: number | string
  badgeClass?: string
}

export interface EntityTab {
  key: string
  label: string
  // A tab can carry more than one badge (e.g. a total count plus a
  // conditional warning count) — pass an empty/omitted array for none.
  badges?: EntityTabBadge[]
  // Mount this tab's slot content on first activation and keep it mounted
  // afterward (v-show toggling only), instead of mounting eagerly with the
  // rest of the shell. Off by default so a plain tab list behaves like a
  // regular Bootstrap nav; opt in per-tab when content is expensive to
  // fetch/render (per-guest panels, live status polling, ...).
  lazy?: boolean
}

const props = withDefaults(defineProps<{
  modelValue: string
  tabs: EntityTab[]
  navClass?: string
  // Wrap the nav strip in Tabler's .card-header (for a shell embedded inside
  // a .card, tab content following as the card's body) instead of a bare
  // nav-tabs strip with its own bottom margin (for a shell placed directly
  // in the page, each tab bringing its own card(s) below).
  cardHeader?: boolean
  // Bottom margin on the bare (non-card-header) nav strip — callers differ
  // (Host uses mb-3, Alerts uses mb-4) and neither is more "correct" than
  // the other, so this is a plain override rather than a baked-in default
  // dressed up as one. Ignored when cardHeader is set.
  navMarginClass?: string
}>(), {
  navClass: undefined,
  cardHeader: false,
  navMarginClass: 'mb-3',
})

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const { t: translate } = useI18n()
const shellId = useId()
const tabButtonRefs = new Map<string, HTMLButtonElement>()

function tabId(key: string): string {
  return `${shellId}-tab-${key}`
}

function panelId(key: string): string {
  return `${shellId}-panel-${key}`
}

function setTabButtonRef(key: string, el: Element | ComponentPublicInstance | null): void {
  if (el instanceof HTMLButtonElement) {
    tabButtonRefs.set(key, el)
  } else {
    tabButtonRefs.delete(key)
  }
}

function onTabKeydown(event: KeyboardEvent, currentIndex: number): void {
  const total = props.tabs.length
  if (total === 0) return

  let targetIndex: number | null = null
  if (event.key === 'ArrowRight') {
    targetIndex = (currentIndex + 1) % total
  } else if (event.key === 'ArrowLeft') {
    targetIndex = (currentIndex - 1 + total) % total
  } else if (event.key === 'Home') {
    targetIndex = 0
  } else if (event.key === 'End') {
    targetIndex = total - 1
  }

  if (targetIndex === null) return
  event.preventDefault()
  const nextTab = props.tabs[targetIndex]
  if (!nextTab) return
  emit('update:modelValue', nextTab.key)
  tabButtonRefs.get(nextTab.key)?.focus()
}

// Tracks which lazy tabs have been activated at least once. Watches the prop
// (rather than only the click handler above) so a tab switch driven from
// outside the shell — e.g. a view restoring the active tab from a ?tab=
// query-string param on load — still marks that tab visited.
const visited = ref(new Set<string>())
watch(() => props.modelValue, (key) => {
  visited.value.add(key)
  tabButtonRefs.get(key)?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
}, { immediate: true })

// The strip may open on a tab beyond its edge (?tab= in the address). Only the
// strip scrolls: scrollIntoView would also move a page whose shell is lower down.
const stripMoved = ref(false)
function revealActive(): void {
  if (stripMoved.value) return
  const button = tabButtonRefs.get(props.modelValue)
  const strip = button?.closest('ul')
  if (!button || !strip) return
  const tab = button.getBoundingClientRect()
  const view = strip.getBoundingClientRect()
  if (tab.right > view.right) strip.scrollLeft += tab.right - view.right
}

// A strip wider than the screen gets a faded edge and the list of every tab.
const stripRef = ref<HTMLElement | null>(null)
const overflowing = ref(false)
const moreToRight = ref(false)
function measure(): void {
  const strip = stripRef.value
  if (!strip) return
  overflowing.value = strip.scrollWidth > strip.clientWidth + 1
  moreToRight.value = strip.scrollLeft + strip.clientWidth < strip.scrollWidth - 1
}
let resizes: ResizeObserver | null = null

const listRef = ref<HTMLElement | null>(null)
const listOpen = ref(false)
useModalChrome(listRef, listOpen, {
  onClose: () => { listOpen.value = false },
  lockScroll: false,
  trapFocus: false,
  autoFocus: 'none',
})
function choose(key: string): void {
  listOpen.value = false
  emit('update:modelValue', key)
}
function closeOnOutsideClick(event: MouseEvent): void {
  if (listOpen.value && !listRef.value?.contains(event.target as Node)) listOpen.value = false
}

// Badges and optional tabs come with the data and push the active tab away, so
// it is followed until the reader moves the strip.
onMounted(() => {
  revealActive()
  measure()
  if (typeof ResizeObserver !== 'undefined' && stripRef.value) {
    resizes = new ResizeObserver(measure)
    resizes.observe(stripRef.value)
  }
  document.addEventListener('click', closeOnOutsideClick, true)
})
onUnmounted(() => {
  resizes?.disconnect()
  document.removeEventListener('click', closeOnOutsideClick, true)
})
watch(() => props.tabs, () => { revealActive(); measure() }, { flush: 'post' })
</script>

<style scoped>
.ui-entity-tabs {
  overflow-y: hidden;
  scrollbar-width: thin;
  -webkit-overflow-scrolling: touch;
}

/* The row only exists under 992 px: the desktop layout is the strip's own. */
.ui-tabs-row {
  display: contents;
}

@media (max-width: 991.98px) {
  .ui-tabs-row {
    display: flex;
    align-items: flex-start;
    width: 100%;
    min-width: 0;
  }

  .ui-entity-tabs {
    flex: 1;
    min-width: 0;
  }

  .ui-entity-tabs.has-more {
    mask-image: linear-gradient(to right, black calc(100% - 2.5rem), transparent);
  }

  .ui-tabs-all {
    position: relative;
    flex-shrink: 0;
  }

  .ui-tabs-menu {
    top: 100%;
    right: 0;
    left: auto;
    z-index: 1010;
    max-height: 60vh;
    min-width: 15rem;
    overflow-y: auto;
  }

  .ui-tabs-menu .dropdown-item {
    min-height: 44px;
    align-items: center;
  }
}
</style>
