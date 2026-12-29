<template>
  <nav
    v-if="!keyboardOpen"
    class="app-bottom-nav d-print-none"
    :aria-label="t('nav.bottom.ariaLabel')"
  >
    <router-link
      v-for="entry in entries"
      :key="entry.to"
      :to="entry.href"
      class="app-bottom-nav__item"
      :class="{ active: isActive(entry.to) && !menuOpen }"
      :aria-current="isActive(entry.to) && !menuOpen ? 'page' : undefined"
    >
      <span class="app-bottom-nav__icon">
        <component
          :is="entry.icon"
          :size="24"
          class="icon"
        />
        <span
          v-if="entry.to === '/alerts' && activeIncidents > 0"
          class="app-bottom-nav__badge"
          :aria-label="t('nav.bottom.activeIncidents', { count: activeIncidents }, activeIncidents)"
        >{{ activeIncidents > 9 ? '9+' : activeIncidents }}</span>
      </span>
      <span class="app-bottom-nav__label">{{ entry.label }}</span>
    </router-link>
    <button
      type="button"
      class="app-bottom-nav__item"
      :class="{ active: menuOpen }"
      aria-controls="sidebar-menu"
      :aria-expanded="menuOpen"
      @click="emit('toggle-menu')"
    >
      <span class="app-bottom-nav__icon">
        <IconMenu2
          :size="24"
          class="icon"
        />
      </span>
      <span class="app-bottom-nav__label">{{ t('nav.bottom.menu') }}</span>
    </button>
  </nav>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconMenu2 } from '@tabler/icons-vue'
import type { NavItem } from '../config/navigation'
import { useKeyboardOpen } from '../composables/useKeyboardOpen'
import { useNotifications } from '../composables/useNotifications'
import { notificationResolved } from '../utils/incidentFormat'

const props = defineProps<{
  /** Every menu entry this account sees. */
  items: NavItem[]
  menuOpen: boolean
  isActive: (to: string) => boolean
}>()

const emit = defineEmits<{ 'toggle-menu': [] }>()

const { t } = useI18n()
const keyboardOpen = useKeyboardOpen()

// Read from the bell's own feed: no request of its own.
const { notifications } = useNotifications()
const activeIncidents = computed(() =>
  notifications.value.filter((n) => n.type === 'alert_incident' && !notificationResolved(n)).length
)

const PREFERRED = ['/', '/alerts', '/apt', '/monitoring']
const FALLBACKS = ['/docker', '/proxmox']

const entries = computed(() => {
  const byPath = new Map(props.items.map((item) => [item.to, item]))
  const spares = FALLBACKS.filter((to) => byPath.has(to))
  return PREFERRED
    .map((to) => (byPath.has(to) ? to : spares.shift()))
    .filter((to): to is string => !!to)
    .map((to) => ({
      to,
      href: to === '/alerts' ? '/alerts?tab=incidents' : to,
      icon: byPath.get(to)!.icon,
      label: t(`nav.bottom.items.${to === '/' ? 'home' : to.slice(1)}`),
    }))
})
</script>

<style scoped>
.app-bottom-nav {
  position: fixed;
  right: 0;
  bottom: 0;
  left: 0;
  /* Under modals, drawers and the bulk action bar, which cover it. */
  z-index: 1030;
  display: flex;
  height: var(--app-bottom-nav-h);
  padding: 0 env(safe-area-inset-right) env(safe-area-inset-bottom) env(safe-area-inset-left);
  background: var(--tblr-bg-surface);
  border-top: 1px solid var(--tblr-border-color);
}

.app-bottom-nav__item {
  display: flex;
  flex: 1 1 0;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  min-width: 0;
  padding: 0 2px;
  background: none;
  border: 0;
  color: var(--ss-text-muted-on-dark);
  /* "Mises à jour" stays whole on a 320 px screen. */
  font-size: clamp(0.625rem, 3vw, 0.6875rem);
  line-height: 1.2;
  text-decoration: none;
}

.app-bottom-nav__item.active {
  color: var(--tblr-primary);
  font-weight: 600;
}

.app-bottom-nav__icon {
  position: relative;
  display: inline-flex;
}

.app-bottom-nav__badge {
  position: absolute;
  top: -4px;
  left: 14px;
  min-width: 1rem;
  padding: 0 4px;
  border-radius: 999px;
  background: var(--tblr-danger);
  color: var(--tblr-white);
  font-size: 0.625rem;
  font-weight: 700;
  line-height: 1rem;
  text-align: center;
}

.app-bottom-nav__label {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
