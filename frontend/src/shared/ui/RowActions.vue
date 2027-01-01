<!-- The actions of a table row. From 768 px: its usual row of buttons. On a phone,
     or at every width with `collapse`: at most one visible button (`primary`), the
     others named in a menu, the dangerous ones last. -->
<template>
  <div
    v-if="isPhone || collapse"
    class="d-flex align-items-center justify-content-end gap-2"
  >
    <button
      v-if="primary"
      type="button"
      class="btn btn-sm d-inline-flex"
      :disabled="primary.disabled || primary.loading"
      :data-test="primary.test"
      @click.stop="primary.run()"
    >
      <span
        v-if="primary.loading"
        class="spinner-border spinner-border-sm me-1"
      />
      {{ primary.label }}
    </button>
    <FloatingMenu
      v-if="menu.length"
      class="btn btn-icon btn-ghost-secondary d-inline-flex"
      :aria-label="t('common.rowActions', { name })"
      data-test="row-actions"
      @click.stop
    >
      <template #trigger>
        <span
          v-if="menu.some((action) => action.loading)"
          class="spinner-border spinner-border-sm"
        />
        <IconDotsVertical
          v-else
          :size="20"
          class="icon"
        />
      </template>
      <template
        v-for="(action, index) in menu"
        :key="action.key"
      >
        <div
          v-if="index > 0 && action.tone === 'danger' && menu[index - 1]?.tone !== 'danger'"
          class="dropdown-divider"
        />
        <button
          type="button"
          role="menuitem"
          class="dropdown-item"
          :class="{ 'text-danger': action.tone === 'danger' }"
          :disabled="action.disabled || action.loading"
          :data-test="action.test"
          @click="action.run()"
        >
          <component
            :is="action.icon"
            :size="20"
            class="icon dropdown-item-icon flex-shrink-0"
            :class="{ 'text-danger': action.tone === 'danger' }"
          />
          <span class="text-wrap text-break">
            {{ action.label }}
            <span
              v-if="action.disabled && action.hint"
              class="d-block small text-secondary text-wrap"
            >{{ action.hint }}</span>
          </span>
        </button>
      </template>
    </FloatingMenu>
  </div>
  <div
    v-else
    class="d-flex align-items-center justify-content-end gap-1"
  >
    <button
      v-for="action in actions"
      :key="action.key"
      type="button"
      class="btn btn-sm"
      :class="[action.button ?? `btn-ghost-${action.tone ?? 'secondary'}`, { 'btn-icon': !action.text }]"
      :disabled="action.disabled || action.loading"
      :title="(action.disabled && action.hint) || action.title || action.label"
      :aria-label="action.text ? undefined : (action.ariaLabel ?? action.label)"
      :data-test="action.test"
      @click.stop="action.run()"
    >
      <span
        v-if="action.loading"
        class="spinner-border spinner-border-sm"
        :class="{ 'me-1': action.text }"
      />
      <component
        :is="action.icon"
        v-else-if="!action.textOnly"
        :size="16"
        class="icon icon-sm"
      />
      {{ action.text }}
    </button>
  </div>
</template>

<script lang="ts">
import type { Component } from 'vue'

export interface RowAction {
  key: string
  /** Text of the menu entry on a phone, tooltip of the button from 768 px. */
  label: string
  /** Accessible name of the icon button, when it says more than the label. */
  ariaLabel?: string
  icon: Component
  run: () => void
  /** `danger` goes last in the phone menu. */
  tone?: 'secondary' | 'success' | 'warning' | 'danger'
  /** Text of the button from 768 px; without it the button shows its icon only. */
  text?: string
  /** From 768 px, show the text without the icon. */
  textOnly?: boolean
  /** Tooltip from 768 px, when it says more than the label. */
  title?: string
  /** Button class from 768 px, when it is not the ghost of the tone. */
  button?: string
  /** The one action that stays visible on a phone. */
  primary?: boolean
  disabled?: boolean
  /** Why the action is disabled. */
  hint?: string
  loading?: boolean
  /** `data-test` of the button. */
  test?: string
}
</script>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconDotsVertical } from '@tabler/icons-vue'
import FloatingMenu from './FloatingMenu.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'

const props = defineProps<{
  actions: RowAction[]
  /** What the row is about, for the accessible name of the menu. */
  name: string
  /** The menu at every width: for rows whose buttons would look alike. */
  collapse?: boolean
}>()

const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')

const primary = computed(() => props.actions.find((action) => action.primary))
const menu = computed(() => {
  const others = props.actions.filter((action) => !action.primary)
  return [...others.filter((a) => a.tone !== 'danger'), ...others.filter((a) => a.tone === 'danger')]
})
</script>
