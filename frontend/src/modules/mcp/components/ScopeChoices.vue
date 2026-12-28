<template>
  <fieldset
    v-for="group in groups"
    :key="group.test"
    class="mb-3"
    :disabled="disabled"
    :data-test="group.test"
  >
    <legend class="form-label">
      {{ group.title }}
    </legend>
    <label
      v-for="s in group.scopes"
      :key="s"
      class="form-check"
    >
      <input
        type="checkbox"
        class="form-check-input"
        :value="s"
        :checked="accepted.includes(s)"
        @change="toggle(s, ($event.target as HTMLInputElement).checked)"
      >
      <span class="form-check-label text-break">{{ scope.name(s) }}</span>
      <span class="form-check-description">{{ scope.hint(s) }}</span>
    </label>
  </fieldset>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { readScopes, toggleScope, writeScopes } from '../lib/scopes'
import { useScopeText } from '../lib/useScopeText'

const props = defineProps<{
  /** The rights that can be chosen, as a scope string. */
  offered: string
  accepted: string[]
  disabled?: boolean
}>()
const emit = defineEmits<{ 'update:accepted': [string[]] }>()

const { t } = useI18n()
const scope = useScopeText()
const groups = computed(() => [
  { test: 'consent-read', title: t('mcp.rights'), scopes: readScopes(props.offered) },
  { test: 'consent-write', title: t('mcp.writeRights'), scopes: writeScopes(props.offered) },
].filter((group) => group.scopes.length))

const toggle = (s: string, checked: boolean): void => emit('update:accepted', toggleScope(props.accepted, props.offered, s, checked))
</script>
