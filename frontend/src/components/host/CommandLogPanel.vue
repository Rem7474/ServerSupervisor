<template>
  <!-- Side panel -->
  <div
    v-show="show"
    ref="rootEl"
    :class="panelClass"
    :role="overlay ? 'dialog' : undefined"
    :aria-modal="overlay ? 'true' : undefined"
  >
    <div
      class="card d-flex flex-column h-100"
      :class="{ 'border-0 rounded-0': overlay || terminalOverlay }"
    >
      <div class="card-header d-flex align-items-center justify-content-between">
        <h3
          v-if="overlay && command"
          class="card-title min-w-0"
        >
          <div class="text-truncate">
            {{ cmdLabel(command) || displayTitle }}
          </div>
          <div class="text-truncate text-secondary small fw-normal">
            {{ command.host_name || command.host_id }}
          </div>
        </h3>
        <h3
          v-else
          class="card-title"
        >
          <IconChevronRight
            :size="24"
            class="icon icon-tabler me-1"
          />
          {{ displayTitle }}
          <slot name="title-suffix" />
        </h3>
        <div class="d-flex gap-1">
          <template v-if="mode === 'log'">
            <!-- Copy -->
            <button
              type="button"
              :class="buttonClass"
              :title="copied ? t('common.commandLogCopiedTooltip') : t('common.commandLogCopyTooltip')"
              :aria-label="copied ? t('common.commandLogCopiedTooltip') : t('common.commandLogCopyTooltip')"
              :disabled="!command"
              @click="copy"
            >
              <IconCopy
                v-if="!copied"
                :size="16"
                class="icon"
              />
              <IconCheck
                v-else
                :size="16"
                class="icon text-success"
              />
            </button>
            <!-- Download -->
            <button
              type="button"
              :class="buttonClass"
              :title="t('common.commandLogDownloadTooltip')"
              :aria-label="t('common.commandLogDownloadTooltip')"
              :disabled="!command"
              @click="download"
            >
              <IconDownload
                :size="16"
                class="icon"
              />
            </button>
            <!-- Clear (optional) -->
            <button
              v-if="clearable"
              type="button"
              :class="buttonClass"
              :title="t('common.commandLogClearTooltip')"
              :aria-label="t('common.commandLogClearTooltip')"
              :disabled="!command"
              @click="$emit('clear')"
            >
              <IconTrash
                :size="16"
                class="icon"
              />
            </button>
          </template>
          <slot name="header-actions" />
          <!-- Close -->
          <button
            type="button"
            :class="buttonClass"
            data-console-close
            :title="t('common.close')"
            :aria-label="t('common.close')"
            @click="$emit('close')"
          >
            <IconX
              :size="16"
              class="icon"
            />
          </button>
        </div>
      </div>

      <div class="card-body d-flex flex-column flex-fill p-0 overflow-hidden">
        <!-- v-show, not v-if: a hosted terminal (xterm) must survive a switch to
             the log view and back, or its DOM node and scrollback are lost.
             Avoid Bootstrap's .d-flex here: its `display: flex !important`
             overrides Vue's inline `display: none` from v-show. -->
        <div
          v-show="mode === 'custom'"
          class="flex-fill overflow-hidden"
          data-test="console-custom"
        >
          <div class="d-flex flex-column h-100">
            <slot />
          </div>
        </div>
        <template v-if="mode === 'log'">
          <!-- Empty state -->
          <div
            v-if="!command"
            class="d-flex align-items-center justify-content-center flex-fill text-secondary"
          >
            <div class="text-center p-4">
              <IconChevronRight
                :size="48"
                class="icon icon-tabler mb-2 opacity-50"
                :stroke-width="1.5"
              />
              <div class="opacity-75">
                {{ displayEmptyText }}
              </div>
              <div class="small mt-1 opacity-50">
                {{ t('common.commandLogEmptyHint') }}
              </div>
            </div>
          </div>

          <!-- Active viewer -->
          <div
            v-else
            class="d-flex flex-column flex-fill overflow-hidden"
          >
            <div
              class="bg-surface-secondary border-bottom px-3 pt-3 pb-2"
              data-test="console-header"
            >
              <div class="d-flex align-items-start justify-content-between mb-2">
                <div class="flex-fill min-w-0">
                  <div
                    v-if="!overlay"
                    class="fw-semibold"
                  >
                    {{ command.host_name || command.host_id }}
                  </div>
                  <div class="d-flex align-items-center gap-2 mt-1 flex-wrap">
                    <span :class="moduleClass(command.module || '')">{{ moduleLabel(command.module || '') }}</span>
                    <code v-if="!overlay">
                      {{ cmdLabel(command) }}
                    </code>
                  </div>
                  <div
                    v-if="command.created_at"
                    class="text-secondary small mt-1"
                  >
                    {{ t('common.commandLogExecutedPrefix') }} {{ formatRelativeTime(command.created_at || '', '—', true) }}
                  </div>
                </div>
                <span
                  :class="statusClass(command.status)"
                  class="ms-2"
                >{{ getExecutionStateLabel(command.status) }}</span>
              </div>
            </div>
            <div
              v-if="structuredOutput?.kind === 'processes'"
              class="flex-fill overflow-auto p-3"
            >
              <ProcessesTable
                :processes="structuredOutput.data"
                in-panel
              />
            </div>
            <div
              v-else-if="structuredOutput?.kind === 'systemd'"
              class="flex-fill overflow-auto p-3"
            >
              <SystemdTable
                :services="structuredOutput.data"
                readonly
                in-panel
              />
            </div>
            <div
              v-else-if="structuredOutput?.kind === 'restic_backup_summary'"
              class="flex-fill overflow-auto p-3"
            >
              <ResticBackupSummaryCard :summary="structuredOutput.data" />
            </div>
            <pre
              v-else
              ref="outputEl"
              class="mb-0 flex-fill overflow-auto rounded-0"
              data-test="console-output"
              @scroll.passive="onOutputScroll"
            >{{ outputText }}</pre>
          </div>
        </template>
      </div>
    </div>
  </div>

  <!-- Floating reopen button -->
  <button
    v-show="!show && (mode === 'custom' || !!command)"
    type="button"
    class="btn btn-primary rounded-pill position-fixed bottom-0 start-0 m-3 mb-7 mb-md-3 z-3 console-fab"
    :title="openLabel"
    :aria-label="openLabel"
    @click="$emit('open')"
  >
    <IconTerminal2
      :size="24"
      class="icon m-0"
    />
    <span class="d-none d-md-inline ms-1">{{ openLabel }}</span>
  </button>

  <ConsoleOverlayChrome
    v-if="overlay && show"
    :root="rootEl"
    @close="$emit('close')"
  />
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconCheck, IconChevronRight, IconCopy, IconDownload, IconTerminal2, IconTrash, IconX } from '@tabler/icons-vue'
import { copyConsoleOutput, downloadConsoleOutput } from '../../utils/consoleOutput'
import { moduleLabel, moduleClass } from '../../utils/moduleMeta'
import { getExecutionStateLabel } from '../../utils/statusClasses'
import { useStatusBadge } from '../../composables/useStatusBadge'
import { useDateFormatter } from '../../composables/useDateFormatter'
import { resolveStructuredOutput } from '../../utils/structuredCommandOutput'
import ProcessesTable from './ProcessesTable.vue'
import SystemdTable from './SystemdTable.vue'
import ResticBackupSummaryCard from './ResticBackupSummaryCard.vue'
import ConsoleOverlayChrome from './ConsoleOverlayChrome'

interface CommandRecord {
  host_name?: string
  host_id?: string
  module?: string
  action?: string
  target?: string
  status?: string
  output?: string
  created_at?: string
  [key: string]: unknown
}

const props = withDefaults(defineProps<{
  command?: CommandRecord | null
  show?: boolean
  title?: string
  emptyText?: string
  wrapperClass?: string
  clearable?: boolean
  // 'log' (default) renders the command-output viewer this component was
  // built for. 'custom' hides the copy/download/clear buttons (meaningless
  // outside a command log) and renders the default slot instead — reused by
  // ProxmoxConsole.vue for a live terminal, so every "console" panel in the
  // app shares the same card/header/FAB shell instead of each screen
  // inventing its own.
  mode?: 'log' | 'custom'
  // Keeps the panel where it is placed on narrow screens too (inside a modal).
  inline?: boolean
}>(), {
  command: null,
  show: false,
  title: undefined,
  emptyText: undefined,
  wrapperClass: '',
  clearable: false,
  mode: 'log',
  inline: false,
})

defineEmits<{
  (e: 'close'): void
  (e: 'open'): void
  (e: 'clear'): void
}>()

const { t } = useI18n()
const { getStatusBadgeClass } = useStatusBadge()
const { formatRelativeTime } = useDateFormatter()

// A terminal ('custom') brings its own full-screen layout.
const narrowQuery = window.matchMedia('(max-width: 991.98px)')
const narrow = ref(narrowQuery.matches)
const onNarrowChange = (e: MediaQueryListEvent) => { narrow.value = e.matches }
narrowQuery.addEventListener('change', onNarrowChange)
onBeforeUnmount(() => narrowQuery.removeEventListener('change', onNarrowChange))
const overlay = computed(() => narrow.value && !props.inline && props.mode === 'log')
const terminalOverlay = computed(() => narrow.value && !props.inline && props.mode === 'custom')
const panelClass = computed(() => {
  if (overlay.value) return 'offcanvas offcanvas-bottom show h-100'
  return terminalOverlay.value ? 'offcanvas offcanvas-top show console-terminal' : props.wrapperClass
})
const rootEl = ref<HTMLElement | null>(null)

// Full screen, the buttons keep their normal size for the thumb.
const buttonClass = computed(() => ['btn btn-icon btn-ghost-secondary', { 'btn-sm': !overlay.value }])
const openLabel = computed(() => props.mode === 'custom' ? displayTitle.value : t('common.commandLogOpenLabel'))
const displayTitle = computed(() => props.title || t('common.commandLogTitle'))
const displayEmptyText = computed(() => props.emptyText || t('common.commandLogEmptyText'))

const outputEl = ref<HTMLElement | null>(null)
const copied = ref(false)

function cmdLabel(cmd: CommandRecord): string {
  return [cmd.action, cmd.target].filter(Boolean).join(' ')
}

function statusClass(status: string | undefined): string {
  return getStatusBadgeClass(status, 'badge bg-warning-lt text-warning')
}

function processCarriageReturns(text: string): string {
  const lines = []
  let currentLine = ''
  for (let i = 0; i < text.length; i++) {
    const ch = text[i]
    if (ch === '\r') {
      if (i + 1 < text.length && text[i + 1] === '\n') {
        lines.push(currentLine)
        currentLine = ''
        i++
      } else {
        // carriage return alone: go back to start of current line (overwrite)
        currentLine = ''
      }
    } else if (ch === '\n') {
      lines.push(currentLine)
      currentLine = ''
    } else {
      currentLine += ch
    }
  }
  if (currentLine) lines.push(currentLine)
  return lines.join('\n')
}

const outputText = computed(() => {
  const raw = props.command?.output
  if (!raw) return t('common.commandLogNoOutput')
  return processCarriageReturns(raw)
})

// Some module/action combinations report structured JSON instead of a human
// log (see utils/structuredCommandOutput.ts) — render those with a proper
// table instead of dumping the JSON as plain text. Falls back to the raw
// <pre> view while the command is still streaming (output isn't valid JSON
// yet) or for any module/action with no known structured shape.
const structuredOutput = computed(() => resolveStructuredOutput(props.command?.module, props.command?.action, props.command?.output))

// The end of the output stays in view until the reader scrolls up.
let followEnd = true
function onOutputScroll(): void {
  const el = outputEl.value
  if (el) followEnd = el.scrollHeight - el.scrollTop - el.clientHeight < 24
}

watch(() => [props.command?.id, props.command?.module, props.command?.action, props.command?.target].join('|'), () => {
  followEnd = true
})

// `show` and the element too: a hidden panel has no height to scroll.
watch([outputText, outputEl, () => props.show], () => {
  // nextTick: v-show has to have displayed the panel.
  void nextTick(() => {
    if (followEnd && outputEl.value) outputEl.value.scrollTop = outputEl.value.scrollHeight
  })
})

async function copy(): Promise<void> {
  await copyConsoleOutput(props.command?.output || '')
  copied.value = true
  setTimeout(() => { copied.value = false }, 2000)
}

function download(): void {
  const name = [props.command?.module, props.command?.action, props.command?.target]
    .filter(Boolean).join('-')
  downloadConsoleOutput(props.command?.output || '', `log-${name || 'command'}.txt`)
}
</script>

<style scoped>
/* The terminal covers what is visible above the soft keyboard: --console-vh is measured by
   ProxmoxConsole from the visual viewport, which no Tabler height can follow. */
.console-terminal {
  --tblr-offcanvas-height: var(--console-vh, 100dvh);
}
</style>
