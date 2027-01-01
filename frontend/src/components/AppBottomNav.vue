<template>
  <nav
    v-if="!keyboardOpen"
    class="navbar sticky-bottom border-top p-0 d-md-none d-print-none"
    :aria-label="t('nav.bottom.ariaLabel')"
  >
    <ul class="nav nav-justified flex-nowrap w-100">
      <li
        v-for="entry in entries"
        :key="entry.to"
        class="nav-item min-w-0"
      >
        <router-link
          :to="entry.href"
          class="nav-link flex-column h-100 px-0 pt-2 pb-1"
          :class="isActive(entry.to) && !menuOpen ? 'active text-primary' : 'text-secondary'"
          :aria-current="isActive(entry.to) && !menuOpen ? 'page' : undefined"
        >
          <span class="position-relative">
            <component
              :is="entry.icon"
              :size="24"
              class="icon"
            />
            <span
              v-if="entry.to === '/alerts' && activeIncidents > 0"
              class="badge badge-sm badge-notification bg-red text-red-fg"
              :aria-label="t('nav.bottom.activeIncidents', { count: activeIncidents }, activeIncidents)"
            >{{ activeIncidents > 9 ? '9+' : activeIncidents }}</span>
          </span>
          <span class="fs-6 text-truncate mw-100">{{ entry.label }}</span>
        </router-link>
      </li>
      <li class="nav-item min-w-0">
        <button
          type="button"
          class="nav-link flex-column w-100 h-100 px-0 pt-2 pb-1 border-0 bg-transparent"
          :class="menuOpen ? 'active text-primary' : 'text-secondary'"
          aria-controls="sidebar-menu"
          :aria-expanded="menuOpen"
          @click="emit('toggle-menu')"
        >
          <IconMenu2
            :size="24"
            class="icon"
          />
          <span class="fs-6">{{ t('nav.bottom.menu') }}</span>
        </button>
      </li>
    </ul>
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
