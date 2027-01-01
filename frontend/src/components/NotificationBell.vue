<template>
  <div
    ref="bellRef"
    :class="isPhone ? 'position-static' : 'dropdown'"
  >
    <!-- Bell button -->
    <button
      type="button"
      class="btn btn-icon position-relative"
      data-test="bell"
      :title="unreadCount > 0 ? t('alerts.notificationBellUnreadTitle', { count: unreadCount }, unreadCount) : t('alerts.notificationBellTitle')"
      :aria-label="unreadCount > 0 ? t('alerts.notificationBellUnreadTitle', { count: unreadCount }, unreadCount) : t('alerts.notificationBellTitle')"
      aria-haspopup="true"
      :aria-expanded="isOpen"
      @click.stop="toggleOpen"
    >
      <IconBell
        :size="16"
        class="icon"
      />
      <span
        v-if="unreadCount > 0"
        class="badge badge-sm badge-notification bg-red text-red-fg"
      ><template v-if="!hasBottomNav">{{ unreadCount > 99 ? '99+' : unreadCount }}</template></span>
    </button>

    <!-- Dropdown panel -->
    <div
      v-if="isOpen"
      class="dropdown-menu dropdown-menu-card show"
      :class="isPhone ? 'w-100' : 'dropdown-menu-end'"
      data-bs-popper="static"
    >
      <!-- Header -->
      <div class="d-flex align-items-center justify-content-between px-3 py-2 border-bottom">
        <div class="fw-semibold text-nowrap">
          {{ t('alerts.notificationBellTitle') }}
          <span
            v-if="notifications.length"
            class="badge bg-secondary-lt text-secondary ms-1"
          >{{ notifications.length }}</span>
        </div>
        <button
          v-if="unreadCount > 0"
          type="button"
          class="btn btn-sm btn-ghost-secondary"
          @click.stop="markAllRead"
        >
          {{ t('alerts.notificationBellMarkAllRead') }}
        </button>
      </div>
      <div
        v-if="browserPermission === 'default'"
        class="d-flex align-items-center justify-content-between gap-2 px-3 py-2 border-bottom small"
      >
        <span class="text-secondary">{{ t('alerts.notificationBellEnableHint') }}</span>
        <button
          type="button"
          class="btn btn-sm"
          @click.stop="enableBrowserNotifications"
        >
          {{ t('alerts.notificationBellEnableButton') }}
        </button>
      </div>

      <!-- List -->
      <div class="navbar-nav-scroll">
        <!-- Loading -->
        <LoadingSkeleton
          v-if="loading && !notifications.length"
          variant="list"
        />

        <!-- Empty -->
        <EmptyState
          v-else-if="!notifications.length"
          :icon="IconBell"
          :title="t('alerts.notificationBellEmptyTitle')"
        />

        <!-- Items -->
        <div
          v-for="item in notifications"
          :key="item.id"
          class="d-flex align-items-start gap-2 px-3 py-2 border-bottom position-relative"
          :class="{ 'bg-surface-secondary': isUnread(item) }"
          data-test="notification-item"
        >
          <!-- Status dot -->
          <div class="flex-shrink-0 mt-1">
            <span
              class="status-dot"
              :class="notificationIconTone(item)"
            />
          </div>

          <!-- Content -->
          <div class="flex-fill min-w-0">
            <div class="d-flex align-items-center justify-content-between gap-2 mb-1">
              <!-- Stretched over the row: touching anywhere opens the subject. -->
              <router-link
                :to="notificationRoute(item)"
                class="fw-semibold small text-reset text-decoration-none text-break min-w-0 stretched-link"
                :title="item.rule_name"
                @click="isOpen = false"
              >
                {{ notificationTitle(item) }}
              </router-link>
              <BadgePill
                v-if="notificationResolved(item)"
                :tone="notificationStateTone(item)"
                :text="notificationStateLabel(item)"
                compact
                class="flex-shrink-0"
              />
              <div
                v-else
                class="d-flex align-items-center gap-1 flex-shrink-0"
              >
                <BadgePill
                  :tone="notificationStateTone(item)"
                  :text="notificationStateLabel(item)"
                  compact
                />
                <button
                  v-if="can('alerts.incidents') && item.type === 'alert_incident'"
                  type="button"
                  class="btn btn-icon btn-sm btn-ghost-success position-relative z-2"
                  data-test="resolve"
                  :title="t('alerts.notificationBellResolveAction')"
                  :aria-label="t('alerts.notificationBellResolveAction')"
                  :disabled="resolvingId === item.id"
                  @click.stop="resolveIncident(item)"
                >
                  <span
                    v-if="resolvingId === item.id"
                    class="spinner-border spinner-border-sm"
                  />
                  <IconCheck
                    v-else
                    :size="14"
                  />
                </button>
              </div>
            </div>
            <div class="d-flex align-items-center justify-content-between text-secondary small">
              <span class="text-truncate">
                <IconServer
                  :size="14"
                  class="me-1"
                />
                {{ item.host_name }}
              </span>
              <span class="flex-shrink-0 ms-2">
                <RelativeTime :date="item.triggered_at || ''" />
              </span>
            </div>
            <div
              v-if="item.type === 'release_tracker_detected' || item.type === 'release_tracker_execution'"
              class="text-secondary small mt-1"
            >
              {{ t('alerts.versionPrefixLabel') }} <code>{{ item.version || '-' }}</code>
              <span class="ms-1">{{ trackerStatusLabel(item.status) }}</span>
            </div>
            <div
              v-else
              class="text-secondary small mt-1"
            >
              {{ t('alerts.notificationBellValuePrefixLabel') }} <code>{{ item.value?.toFixed(2) }}</code>
              <span class="ms-1">{{ metricUnit(item.metric) }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- Footer -->
      <div class="px-3 py-2 text-center border-top">
        <router-link
          to="/alerts?tab=incidents"
          class="text-secondary small text-decoration-none"
          @click="isOpen = false"
        >
          {{ t('alerts.notificationBellViewAllLink') }}
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '../composables/useMediaQuery'
import { IconBell, IconCheck, IconServer } from '@tabler/icons-vue'
import BadgePill from './common/BadgePill.vue'
import EmptyState from './EmptyState.vue'
import LoadingSkeleton from './LoadingSkeleton.vue'
import RelativeTime from './RelativeTime.vue'
import { useModalChrome } from '../composables/useModalChrome'
import { useNotifications } from '../composables/useNotifications'
import {
  notificationIconTone,
  notificationStateLabel,
  notificationStateTone,
} from '../utils/notificationBadges'
import { can } from '../shared/auth'

const { t } = useI18n()
// On a phone the panel spans the header: anchored to the bell it would run off the screen.
const isPhone = useMediaQuery('(max-width: 575.98px)')
// The bottom bar counts the incidents: a second number here, of unread messages, would contradict it.
const hasBottomNav = useMediaQuery('(max-width: 767.98px)')
const bellRef = ref<HTMLElement | null>(null)
const isOpen = ref(false)

// Not a modal: Escape and a browser back close it.
useModalChrome(bellRef, isOpen, { onClose: () => { isOpen.value = false }, lockScroll: false, trapFocus: false })

const {
  notifications,
  loading,
  unreadCount,
  resolvingId,
  fetchNotifications,
  markAllRead,
  resolveIncident,
  isUnread,
  metricUnit,
  trackerStatusLabel,
  notificationResolved,
  notificationTitle,
  notificationRoute,
  browserPermission,
  enableBrowserNotifications,
} = useNotifications()

function toggleOpen(): void {
  isOpen.value = !isOpen.value
  if (isOpen.value) void fetchNotifications()
}

function onClickOutside(e: MouseEvent): void {
  // A dialog opened from the panel (confirmation) is not a click elsewhere.
  if ((e.target as Element).closest?.('.modal')) return
  if (bellRef.value && !bellRef.value.contains(e.target as Node)) {
    isOpen.value = false
  }
}

onMounted(() => {
  document.addEventListener('click', onClickOutside)
})

onUnmounted(() => {
  document.removeEventListener('click', onClickOutside)
})
</script>
