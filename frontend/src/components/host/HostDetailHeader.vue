<template>
  <div class="page-header mb-3">
    <div class="d-flex flex-column flex-lg-row align-items-lg-start justify-content-between gap-3">
      <div>
        <div class="page-pretitle">
          <router-link
            to="/"
            class="text-decoration-none"
          >
            {{ t('nav.sections.control.items.dashboard') }}
          </router-link>
          <span class="text-muted mx-1">/</span>
          <span>{{ t('host.hostBreadcrumb') }}</span>
        </div>
        <div class="d-flex flex-wrap align-items-center gap-2">
          <h1 class="page-title mb-0">
            {{ host?.name || host?.hostname || t('host.loadingLabel') }}
          </h1>
          <span
            v-if="host"
            :class="hostStatusClass(host.status)"
            :aria-label="t('host.hostStatusAriaLabel', { status: formatHostStatus(host.status) })"
          >
            <span :class="['status-dot', host.status === 'online' ? 'status-dot-animated' : '']" />
            {{ formatHostStatus(host.status) }}
          </span>
        </div>
        <div class="text-secondary mt-1">
          {{ host?.hostname || t('host.notConnected') }} - {{ host?.os || t('host.unknownOs') }} - {{ host?.ip_address }}
          <span v-if="host?.last_seen">- {{ t('host.lastActivityLabel') }} <RelativeTime :date="host.last_seen" /></span>
        </div>
        <div
          v-if="host?.agent_version || host?.tags?.length"
          class="d-flex flex-wrap align-items-center gap-2 mt-1"
        >
          <BadgePill
            v-if="host?.agent_version"
            :tone="isAgentUpToDate(host.agent_version) ? 'success' : 'warning'"
            :text="t('host.agentVersionBadge', { version: host.agent_version })"
            :aria-label="isAgentUpToDate(host.agent_version) ? t('host.agentUpToDateAriaSuffix', { version: host.agent_version }) : t('host.agentUpdateAvailableAriaSuffix', { version: host.agent_version })"
            :title="isAgentUpToDate(host.agent_version) ? t('host.agentUpToDateTitle') : t('host.agentUpdateAvailableTitle')"
            compact
          />
          <ul
            v-if="host?.tags?.length"
            class="list-inline mb-0 d-flex flex-wrap gap-1"
            :aria-label="t('host.tagsListAriaLabel')"
          >
            <li
              v-for="tag in host.tags"
              :key="tag"
              class="list-inline-item m-0"
            >
              <span class="badge bg-secondary-lt text-secondary">{{ tag }}</span>
            </li>
          </ul>
        </div>
      </div>
      <div class="d-flex flex-wrap align-items-center justify-content-lg-end gap-2">
        <button
          v-if="hasGuestConsole"
          type="button"
          class="btn btn-outline-primary"
          :disabled="consoleActive"
          @click="$emit('open-console')"
        >
          <IconTerminal2
            :size="16"
            class="icon me-1"
          />
          {{ hasVncConsole ? t('host.consoleVncButtonLabel') : t('host.consoleTabLabel') }}
        </button>
        <div
          v-if="compact && hasMenu"
          ref="menuRef"
          class="dropdown"
        >
          <button
            type="button"
            class="btn btn-icon"
            :aria-label="t('host.moreActionsLabel')"
            :title="t('host.moreActionsLabel')"
            aria-haspopup="menu"
            :aria-expanded="menuOpen"
            @click="menuOpen = !menuOpen"
          >
            <IconDots
              :size="16"
              class="icon"
            />
          </button>
          <div
            v-if="menuOpen"
            class="dropdown-menu show"
            role="menu"
          >
            <button
              v-if="can('hosts.manage')"
              type="button"
              role="menuitem"
              class="dropdown-item"
              @click="choose(() => $emit('edit'))"
            >
              <IconPencil
                :size="16"
                class="icon dropdown-item-icon"
              />
              {{ t('host.editLabel') }}
            </button>
            <button
              v-if="canUpdateAgent"
              type="button"
              role="menuitem"
              class="dropdown-item"
              :disabled="agentUpdateLoading"
              @click="choose(() => $emit('update-agent'))"
            >
              <IconRefresh
                :size="16"
                class="icon dropdown-item-icon"
              />
              {{ t('host.updateAgentLabel') }}
            </button>
            <button
              v-if="canLinkProxmox"
              type="button"
              role="menuitem"
              class="dropdown-item"
              @click="choose(() => $emit('link-proxmox'))"
            >
              <IconLink
                :size="16"
                class="icon dropdown-item-icon"
              />
              {{ t('host.linkToProxmoxLabel') }}
            </button>
            <template v-if="can('hosts.manage')">
              <div class="dropdown-divider" />
              <button
                type="button"
                role="menuitem"
                class="dropdown-item text-danger"
                @click="choose(() => $emit('delete'))"
              >
                <IconTrash
                  :size="16"
                  class="icon dropdown-item-icon"
                />
                {{ t('host.deleteLabel') }}
              </button>
            </template>
          </div>
        </div>
        <template v-if="!compact">
          <button
            v-if="can('hosts.manage')"
            type="button"
            class="btn"
            @click="$emit('edit')"
          >
            <IconPencil
              :size="16"
              class="icon me-1"
            />
            {{ t('host.editLabel') }}
          </button>
          <button
            v-if="canUpdateAgent"
            type="button"
            class="btn btn-outline-primary"
            :disabled="agentUpdateLoading"
            @click="$emit('update-agent')"
          >
            <IconRefresh
              :size="16"
              class="icon me-1"
            />
            {{ t('host.updateAgentLabel') }}
          </button>
          <button
            v-if="can('hosts.manage')"
            type="button"
            class="btn btn-outline-danger"
            @click="$emit('delete')"
          >
            <IconTrash
              :size="16"
              class="icon me-1"
            />
            {{ t('host.deleteLabel') }}
          </button>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { IconDots, IconLink, IconPencil, IconRefresh, IconTerminal2, IconTrash } from '@tabler/icons-vue'
import { useMediaQuery } from '../../composables/useMediaQuery'
import { useModalChrome } from '../../composables/useModalChrome'
import { useI18n } from 'vue-i18n'
import RelativeTime from '../RelativeTime.vue'
import BadgePill from '../common/BadgePill.vue'
import { formatHostStatus, hostStatusClass } from '../../utils/formatHostStatus'
import type { HostRecord } from '../../types/hostDetail'
import { can } from '../../shared/auth'

const props = withDefaults(defineProps<{
  host: HostRecord | null
  canUpdateAgent: boolean
  agentUpdateLoading: boolean
  isAgentUpToDate: (version: string) => boolean
  hasGuestConsole?: boolean
  hasVncConsole?: boolean
  consoleActive?: boolean
  canLinkProxmox?: boolean
}>(), {
  hasGuestConsole: false,
  hasVncConsole: false,
  consoleActive: false,
  canLinkProxmox: false,
})

defineEmits<{
  edit: []
  'update-agent': []
  delete: []
  'open-console': []
  'link-proxmox': []
}>()

const { t } = useI18n()

// Under 992 px the console stays in sight and the other actions go in a menu.
const compact = useMediaQuery('(max-width: 991.98px)')
const hasMenu = computed(() => can('hosts.manage') || props.canUpdateAgent || props.canLinkProxmox)
const menuRef = ref<HTMLElement | null>(null)
const menuOpen = ref(false)
useModalChrome(menuRef, menuOpen, {
  onClose: () => { menuOpen.value = false },
  lockScroll: false,
  trapFocus: false,
  autoFocus: 'none',
})
function choose(action: () => void): void {
  menuOpen.value = false
  action()
}
function closeOnOutsideClick(event: MouseEvent): void {
  if (menuOpen.value && !menuRef.value?.contains(event.target as Node)) menuOpen.value = false
}
onMounted(() => document.addEventListener('click', closeOnOutsideClick, true))
onUnmounted(() => document.removeEventListener('click', closeOnOutsideClick, true))
</script>
