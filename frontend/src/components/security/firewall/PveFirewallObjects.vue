<template>
  <div>
    <div
      v-if="error"
      class="alert alert-danger mt-3"
      role="alert"
      data-test="object-error"
    >
      {{ error }}
    </div>

    <section v-if="hasObjects && (editTarget || ipsets.length)">
      <h4 class="mt-4 mb-2">
        {{ t('firewall.ipsets') }}
      </h4>
      <div
        v-for="s in ipsets"
        :key="s.name"
        class="mb-3"
        data-test="ipset"
      >
        <div class="d-flex align-items-center gap-2 flex-wrap">
          <span class="fw-medium text-break">{{ s.name }}</span>
          <span class="text-muted small">· {{ t('firewall.entries', { count: s.entries?.length ?? 0 }, s.entries?.length ?? 0) }}</span>
          <button
            v-if="editTarget"
            type="button"
            class="btn btn-icon btn-sm btn-ghost-danger"
            :title="s.entries?.length ? t('firewall.ipsetNotEmpty') : t('firewall.ruleDelete')"
            :aria-label="`${t('firewall.ruleDelete')} ${s.name}`"
            :disabled="!!s.entries?.length"
            data-test="ipset-delete"
            @click="remove('ipsets', s.name)"
          >
            <IconTrash :size="14" />
          </button>
        </div>
        <ul class="list-unstyled font-monospace small mb-1">
          <li
            v-for="e in s.entries ?? []"
            :key="e.cidr"
            class="d-flex align-items-center gap-2"
            data-test="ipset-entry"
          >
            <span class="text-break">
              {{ e.nomatch ? '!' : '' }}{{ e.cidr }}
              <span
                v-if="e.comment"
                class="text-muted"
              > # {{ e.comment }}</span>
            </span>
            <button
              v-if="editTarget"
              type="button"
              class="btn btn-icon btn-sm btn-ghost-danger flex-shrink-0 ms-auto ms-md-0"
              :title="t('firewall.ruleDelete')"
              :aria-label="`${t('firewall.ruleDelete')} ${e.cidr}`"
              data-test="entry-delete"
              @click="removeEntry(s.name, e.cidr)"
            >
              <IconTrash :size="12" />
            </button>
          </li>
        </ul>
        <form
          v-if="editTarget"
          class="row g-2"
          data-test="entry-form"
          @submit.prevent="addEntry(s.name)"
        >
          <div class="col-md-4">
            <input
              v-model.trim="entry(s.name).cidr"
              type="text"
              class="form-control form-control-sm font-monospace"
              :aria-label="t('firewall.fieldCidr')"
              :placeholder="t('firewall.fieldCidr')"
              :list="`${uid}-aliases`"
              required
              autocapitalize="none"
              autocorrect="off"
              spellcheck="false"
              inputmode="url"
            >
          </div>
          <div class="col-md-4">
            <input
              v-model="entry(s.name).comment"
              type="text"
              class="form-control form-control-sm"
              :aria-label="t('firewall.fieldComment')"
              :placeholder="t('firewall.fieldComment')"
            >
          </div>
          <div class="col-md-2">
            <label class="form-check mb-0 mt-1">
              <input
                v-model="entry(s.name).nomatch"
                type="checkbox"
                class="form-check-input"
              >
              <span class="form-check-label">{{ t('firewall.fieldNomatch') }}</span>
            </label>
          </div>
          <div class="col-md-2">
            <button
              type="submit"
              class="btn btn-sm w-100"
              :disabled="saving"
            >
              {{ t('firewall.addEntry') }}
            </button>
          </div>
        </form>
      </div>
      <form
        v-if="editTarget"
        class="row g-2"
        data-test="ipset-form"
        @submit.prevent="addNamed('ipsets', newIpset)"
      >
        <div class="col-md-4">
          <input
            v-model.trim="newIpset.name"
            type="text"
            class="form-control form-control-sm"
            :aria-label="t('firewall.newIpset')"
            :placeholder="t('firewall.newIpset')"
            required
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
          >
        </div>
        <div class="col-md-6">
          <input
            v-model="newIpset.comment"
            type="text"
            class="form-control form-control-sm"
            :aria-label="t('firewall.fieldComment')"
            :placeholder="t('firewall.fieldComment')"
          >
        </div>
        <div class="col-md-2">
          <button
            type="submit"
            class="btn btn-sm w-100"
            :disabled="saving"
          >
            {{ t('firewall.create') }}
          </button>
        </div>
      </form>
    </section>

    <section v-if="hasObjects && (editTarget || aliases.length)">
      <h4 class="mt-4 mb-2">
        {{ t('firewall.aliases') }}
      </h4>
      <datalist :id="`${uid}-aliases`">
        <option
          v-for="a in aliases"
          :key="a.name"
          :value="a.name"
        />
      </datalist>
      <ul class="list-unstyled font-monospace small">
        <li
          v-for="a in aliases"
          :key="a.name"
          data-test="alias"
        >
          {{ a.name }} = {{ a.cidr }}
          <span
            v-if="a.comment"
            class="text-muted"
          > # {{ a.comment }}</span>
          <template v-if="editTarget">
            <button
              type="button"
              class="btn btn-icon btn-sm btn-ghost-secondary"
              :title="t('firewall.ruleEdit')"
              :aria-label="`${t('firewall.ruleEdit')} ${a.name}`"
              data-test="alias-edit"
              @click="editAlias(a)"
            >
              <IconPencil :size="12" />
            </button>
            <button
              type="button"
              class="btn btn-icon btn-sm btn-ghost-danger"
              :title="t('firewall.ruleDelete')"
              :aria-label="`${t('firewall.ruleDelete')} ${a.name}`"
              data-test="alias-delete"
              @click="remove('aliases', a.name)"
            >
              <IconTrash :size="12" />
            </button>
          </template>
        </li>
      </ul>
      <form
        v-if="editTarget"
        class="row g-2"
        data-test="alias-form"
        @submit.prevent="saveAlias"
      >
        <div class="col-md-3">
          <input
            v-model.trim="alias.name"
            type="text"
            class="form-control form-control-sm"
            :aria-label="t('firewall.newAlias')"
            :placeholder="t('firewall.newAlias')"
            :readonly="editingAlias"
            required
          >
        </div>
        <div class="col-md-3">
          <input
            v-model.trim="alias.cidr"
            type="text"
            class="form-control form-control-sm font-monospace"
            :aria-label="t('firewall.fieldCidr')"
            :placeholder="t('firewall.fieldCidr')"
            required
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
            inputmode="url"
          >
        </div>
        <div class="col-md-4">
          <input
            v-model="alias.comment"
            type="text"
            class="form-control form-control-sm"
            :aria-label="t('firewall.fieldComment')"
            :placeholder="t('firewall.fieldComment')"
          >
        </div>
        <div class="col-md-2 d-flex gap-1">
          <button
            type="submit"
            class="btn btn-sm flex-fill"
            :disabled="saving"
          >
            {{ editingAlias ? t('firewall.save') : t('firewall.create') }}
          </button>
          <button
            v-if="editingAlias"
            type="button"
            class="btn btn-sm"
            :aria-label="t('common.cancel')"
            @click="resetAlias"
          >
            ×
          </button>
        </div>
      </form>
    </section>

    <section v-if="isCluster && (editTarget || groups.length)">
      <h4 class="mt-4 mb-2">
        {{ t('firewall.groups') }}
      </h4>
      <div
        v-for="g in groups"
        :key="g.group"
        class="mb-3"
        data-test="group"
      >
        <PveFirewallRuleSection
          :rules="g.rules ?? []"
          :revision="revision"
          :edit-target="editTarget ? { ...editTarget, group: g.group } : null"
          :macros="macros"
          :addresses="addresses"
          :guests="guests"
          @changed="$emit('changed')"
        >
          <template #title>
            {{ g.group }}
            <span class="text-muted small">· {{ t('firewall.rulesCount', { count: g.rules?.length ?? 0 }, g.rules?.length ?? 0) }}</span>
            <button
              v-if="editTarget"
              type="button"
              class="btn btn-icon btn-sm btn-ghost-danger"
              :title="g.rules?.length ? t('firewall.groupNotEmpty') : t('firewall.ruleDelete')"
              :aria-label="`${t('firewall.ruleDelete')} ${g.group}`"
              :disabled="!!g.rules?.length"
              data-test="group-delete"
              @click="remove('groups', g.group)"
            >
              <IconTrash :size="14" />
            </button>
          </template>
        </PveFirewallRuleSection>
      </div>
      <form
        v-if="editTarget"
        class="row g-2"
        data-test="group-form"
        @submit.prevent="addNamed('groups', newGroup)"
      >
        <div class="col-md-4">
          <input
            v-model.trim="newGroup.name"
            type="text"
            class="form-control form-control-sm"
            :aria-label="t('firewall.newGroup')"
            :placeholder="t('firewall.newGroup')"
            required
            autocapitalize="none"
            autocorrect="off"
            spellcheck="false"
          >
        </div>
        <div class="col-md-6">
          <input
            v-model="newGroup.comment"
            type="text"
            class="form-control form-control-sm"
            :aria-label="t('firewall.fieldComment')"
            :placeholder="t('firewall.fieldComment')"
          >
        </div>
        <div class="col-md-2">
          <button
            type="submit"
            class="btn btn-sm w-100"
            :disabled="saving"
          >
            {{ t('firewall.create') }}
          </button>
        </div>
      </form>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconPencil, IconTrash } from '@tabler/icons-vue'
import api from '../../../api'
import PveFirewallRuleSection from './PveFirewallRuleSection.vue'
import { usePveFirewallWrite } from '../../../composables/usePveFirewallWrite'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import type { PveFirewallMacro, PveFirewallObjectInput, PveFirewallObjectMethod, PveFirewallScopeKind, PveFirewallSnapshot, PveFirewallTarget } from '../../../types/pveFirewall'

const props = defineProps<{
  kind: PveFirewallScopeKind
  snapshot: PveFirewallSnapshot
  revision: string
  editTarget?: PveFirewallTarget | null
  macros: PveFirewallMacro[]
  addresses: string[]
  guests: string[]
}>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const uid = useId()
const confirmDialog = useConfirmDialog()
const { saving, error, write } = usePveFirewallWrite(t('firewall.lockoutTitle'), t('firewall.saveError'))

const hasObjects = computed(() => props.kind !== 'node')
const isCluster = computed(() => props.kind === 'cluster')
const ipsets = computed(() => props.snapshot.ipsets ?? [])
const aliases = computed(() => props.snapshot.aliases ?? [])
const groups = computed(() => props.snapshot.groups ?? [])

const newIpset = reactive({ name: '', comment: '' })
const newGroup = reactive({ name: '', comment: '' })
const alias = reactive({ name: '', cidr: '', comment: '' })
const editingAlias = ref(false)
const entries = reactive<Record<string, { cidr: string; comment: string; nomatch: boolean }>>({})

function entry(set: string): { cidr: string; comment: string; nomatch: boolean } {
  entries[set] ??= { cidr: '', comment: '', nomatch: false }
  return entries[set]
}

/** Sends one object write and reloads the scope when it went through. */
async function send(method: PveFirewallObjectMethod, path: string, object: PveFirewallObjectInput): Promise<boolean> {
  const target = props.editTarget
  if (!target) return false
  const ok = await write((confirmLockout) =>
    api.writePveFirewallObject(method, path, target, { ...object, confirm_lockout: confirmLockout }))
  if (ok) emit('changed')
  return ok
}

async function confirmRemoval(name: string): Promise<boolean> {
  return confirmDialog.confirm({
    title: t('firewall.deleteObjectTitle'),
    message: t('firewall.deleteObjectMessage', { name }),
    variant: 'danger',
    destructive: true,
  })
}

async function remove(path: 'ipsets' | 'aliases' | 'groups', name: string): Promise<void> {
  if (!await confirmRemoval(name)) return
  // The address is only checked on create and update.
  await send('delete', path, { name })
}

async function removeEntry(set: string, cidr: string): Promise<void> {
  if (!await confirmRemoval(cidr)) return
  await send('delete', `ipsets/${set}/entries`, { cidr })
}

async function addEntry(set: string): Promise<void> {
  if (await send('post', `ipsets/${set}/entries`, { ...entry(set) })) delete entries[set]
}

async function addNamed(path: 'ipsets' | 'groups', form: { name: string; comment: string }): Promise<void> {
  if (await send('post', path, { ...form })) Object.assign(form, { name: '', comment: '' })
}

function editAlias(a: { name: string; cidr: string; comment?: string }): void {
  Object.assign(alias, { name: a.name, cidr: a.cidr, comment: a.comment ?? '' })
  editingAlias.value = true
}

function resetAlias(): void {
  Object.assign(alias, { name: '', cidr: '', comment: '' })
  editingAlias.value = false
}

async function saveAlias(): Promise<void> {
  if (await send(editingAlias.value ? 'put' : 'post', 'aliases', { ...alias })) resetAlias()
}
</script>
