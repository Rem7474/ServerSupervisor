import { describe, it, expect, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import CommandLogPanel from './CommandLogPanel.vue'

beforeEach(() => {
  setLocale('fr')
})

const baseCommand = {
  host_name: 'web-01',
  module: 'processes',
  action: 'list',
  status: 'completed',
  created_at: new Date().toISOString(),
}

describe('CommandLogPanel', () => {
  it('renders the processes table for a completed module=processes/action=list command', () => {
    const wrapper = mount(CommandLogPanel, {
      props: {
        show: true,
        command: {
          ...baseCommand,
          output: JSON.stringify([
            { pid: 1, name: 'systemd', user: 'root', cpu_pct: 0.1, mem_pct: 0.2, mem_rss_kb: 1024, state: 'S' },
          ]),
        },
      },
    })
    expect(wrapper.find('table').exists()).toBe(true)
    expect(wrapper.text()).toContain('systemd')
    expect(wrapper.find('pre[data-test="console-output"]').exists()).toBe(false)
  })

  it('renders the systemd table (read-only, no action buttons) for a completed module=systemd/action=list command', () => {
    const wrapper = mount(CommandLogPanel, {
      props: {
        show: true,
        command: {
          ...baseCommand,
          module: 'systemd',
          action: 'list',
          output: JSON.stringify([
            { name: 'nginx.service', active_state: 'active', sub_state: 'running', description: 'web server' },
          ]),
        },
      },
    })
    expect(wrapper.find('table').exists()).toBe(true)
    expect(wrapper.text()).toContain('nginx.service')
    expect(wrapper.text()).not.toContain('Actions')
    expect(wrapper.find('pre[data-test="console-output"]').exists()).toBe(false)
  })

  it('renders a summary card for a completed module=restic/action=run_backup command', () => {
    const wrapper = mount(CommandLogPanel, {
      props: {
        show: true,
        command: {
          ...baseCommand,
          module: 'restic',
          action: 'run_backup',
          output: JSON.stringify({ status: 'ok', profile: 'files', duration_sec: 42, snapshot_id: 'abc123' }),
        },
      },
    })
    expect(wrapper.text()).toContain('abc123')
    const badges = wrapper.findAll('.badge')
    expect(badges[badges.length - 1].text()).toBe('OK')
    expect(wrapper.find('table').exists()).toBe(false)
    expect(wrapper.find('pre[data-test="console-output"]').exists()).toBe(false)
  })

  it('falls back to raw output for a non-processes module', () => {
    const wrapper = mount(CommandLogPanel, {
      props: {
        show: true,
        command: { ...baseCommand, module: 'apt', action: 'upgrade', output: 'Reading package lists...' },
      },
    })
    expect(wrapper.find('table').exists()).toBe(false)
    expect(wrapper.find('pre[data-test="console-output"]').text()).toContain('Reading package lists')
  })

  it('falls back to raw output while a processes command is still streaming (not valid JSON yet)', () => {
    const wrapper = mount(CommandLogPanel, {
      props: {
        show: true,
        command: { ...baseCommand, status: 'running', output: '[{"pid":1,"name":"sys' },
      },
    })
    expect(wrapper.find('table').exists()).toBe(false)
    expect(wrapper.find('pre[data-test="console-output"]').exists()).toBe(true)
  })

  // mode="custom" is what ProxmoxConsole.vue reuses to render a live xterm.js
  // terminal inside the same card/header/FAB shell every other console panel
  // in the app uses — the log-viewer body and its copy/download/clear
  // buttons (meaningless for a live PTY) are irrelevant in this mode.
  describe('mode="custom"', () => {
    it('renders the default slot instead of the log viewer, and hides copy/download/clear', () => {
      const wrapper = mount(CommandLogPanel, {
        props: { show: true, mode: 'custom', title: 'Console' },
        slots: { default: '<div class="my-terminal">terminal here</div>' },
      })
      expect(wrapper.find('.my-terminal').exists()).toBe(true)
      expect(wrapper.find('pre[data-test="console-output"]').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('Aucun log sélectionné')
      expect(wrapper.find('button[title="Copier la sortie"]').exists()).toBe(false)
      expect(wrapper.find('button[title="Télécharger (.txt)"]').exists()).toBe(false)
    })

    it('still renders the close button and title-suffix/header-actions slots', async () => {
      const wrapper = mount(CommandLogPanel, {
        props: { show: true, mode: 'custom', title: 'Console' },
        slots: {
          default: '<div />',
          'title-suffix': '<span class="my-badge">connecté</span>',
          'header-actions': '<button class="my-action">Rouvrir</button>',
        },
      })
      expect(wrapper.find('.my-badge').exists()).toBe(true)
      expect(wrapper.find('.my-action').exists()).toBe(true)

      await wrapper.find('button[title="Fermer"]').trigger('click')
      expect(wrapper.emitted('close')).toBeTruthy()
    })

    it('shows the FAB reopen button when hidden (v-show, not unmounted), same as mode="log"', () => {
      const wrapper = mount(CommandLogPanel, {
        props: { show: false, mode: 'custom', title: 'Console' },
        slots: { default: '<div class="my-terminal" />' },
      })
      expect(wrapper.find('.console-fab').isVisible()).toBe(true)
      // The slotted content stays mounted (v-show), not torn down — this is
      // the whole point of ProxmoxConsole reusing this shell instead of a
      // v-if modal: hiding must not lose the live session.
      expect(wrapper.find('.my-terminal').exists()).toBe(true)
    })
  })
  it('renders accessible btn-icon copy button and 16px close icon without inline styles', () => {
    const wrapper = mount(CommandLogPanel, {
      props: {
        show: true,
        command: { ...baseCommand, output: 'ok' },
      },
    })
    const copyBtn = wrapper.find('button[title="Copier la sortie"]')
    expect(copyBtn.exists()).toBe(true)
    expect(copyBtn.classes()).toContain('btn-icon')
    expect(copyBtn.attributes('aria-label')).toBe('Copier la sortie')

    const closeBtn = wrapper.find('button[title="Fermer"]')
    const closeSvg = closeBtn.find('svg')
    expect(closeSvg.attributes('width')).toBe('16')
    expect(closeSvg.attributes('height')).toBe('16')

    const headerInfo = wrapper.find('[data-test="console-header"] .flex-fill')
    expect(headerInfo.classes()).toContain('min-w-0')
    expect(headerInfo.attributes('style')).toBeUndefined()
  })

  it('keeps the custom slot mounted when the mode switches to log', async () => {
    const wrapper = mount(CommandLogPanel, {
      props: { show: true, mode: 'custom' },
      slots: { default: '<div class="hosted-terminal" />' },
    })
    const customContainer = wrapper.find('[data-test="console-custom"]')
    // Must not use Bootstrap's .d-flex (`display: flex !important`), which overrides v-show's inline `display: none`.
    expect(customContainer.classes()).not.toContain('d-flex')

    const terminal = wrapper.find('.hosted-terminal').element
    await wrapper.setProps({ mode: 'log' })
    expect(wrapper.find('.hosted-terminal').element).toBe(terminal)
    expect(customContainer.attributes('style')).toContain('display: none')
    await wrapper.setProps({ mode: 'custom' })
    expect(customContainer.attributes('style') ?? '').not.toContain('display: none')
  })

})

describe('CommandLogPanel on a narrow screen', () => {
  const command = { ...baseCommand, module: 'apt', action: 'upgrade', output: 'a\nb' }
  const realMatchMedia = window.matchMedia

  beforeEach(() => {
    window.matchMedia = ((query: string) => ({
      matches: true, media: query, addEventListener: () => {}, removeEventListener: () => {},
    })) as unknown as typeof window.matchMedia
  })
  afterEach(() => {
    window.matchMedia = realMatchMedia
    document.body.style.overflow = ''
  })

  it('covers the screen, names the command and the host, and closes on Escape', async () => {
    const wrapper = mount(CommandLogPanel, { props: { show: true, command }, attachTo: document.body })
    await flushPromises()

    expect(wrapper.find('.offcanvas').attributes('role')).toBe('dialog')
    expect(wrapper.find('.offcanvas .card-title').text()).toContain('upgrade')
    expect(wrapper.find('.offcanvas .card-title').text()).toContain('web-01')
    expect(document.body.style.overflow).toBe('hidden')
    expect(document.activeElement?.hasAttribute('data-console-close')).toBe(true)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(wrapper.emitted('close')).toHaveLength(1)

    await wrapper.setProps({ show: false })
    expect(document.body.style.overflow).toBe('')
    wrapper.unmount()
  })

  it('stays in the flow when inline', async () => {
    const wrapper = mount(CommandLogPanel, { props: { show: true, command, inline: true } })
    await flushPromises()

    expect(wrapper.find('.offcanvas').exists()).toBe(false)
    expect(document.body.style.overflow).not.toBe('hidden')
  })
})

describe('CommandLogPanel output and reopen button', () => {
  it('offers to come back only when there is a command, or a terminal', () => {
    const shown = (props: Record<string, unknown>) =>
      (mount(CommandLogPanel, { props }).find('.console-fab').element as HTMLElement).style.display !== 'none'

    expect(shown({ show: false })).toBe(false)
    expect(shown({ show: false, command: baseCommand })).toBe(true)
    expect(shown({ show: false, mode: 'custom' })).toBe(true)
  })

  it('follows the end of the output until the reader scrolls up', async () => {
    const command = { ...baseCommand, module: 'apt', action: 'update', output: 'one' }
    const wrapper = mount(CommandLogPanel, { props: { show: true, command } })
    const pre = wrapper.find('pre[data-test="console-output"]')
    const el = pre.element as HTMLElement
    Object.defineProperty(el, 'scrollHeight', { value: 500, configurable: true })
    Object.defineProperty(el, 'clientHeight', { value: 100, configurable: true })

    await wrapper.setProps({ command: { ...command, output: 'one\ntwo' } })
    await flushPromises()
    expect(el.scrollTop).toBe(500)

    el.scrollTop = 50
    await pre.trigger('scroll')
    await wrapper.setProps({ command: { ...command, output: 'one\ntwo\nthree' } })
    await flushPromises()
    expect(el.scrollTop).toBe(50)
  })
})
