import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../i18n'
import { useConfirmDialog } from '../composables/useConfirmDialog'

vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/', query: {} }),
  useRouter: () => ({ replace: vi.fn() }),
}))

const {
  getAllScheduledTasks, getHosts, updateScheduledTask, runScheduledTask, getScheduledTaskExecutions,
} = vi.hoisted(() => ({
  getAllScheduledTasks: vi.fn(),
  getHosts: vi.fn(),
  updateScheduledTask: vi.fn(),
  runScheduledTask: vi.fn(),
  getScheduledTaskExecutions: vi.fn(),
}))

vi.mock('../api', () => ({
  default: { getAllScheduledTasks, getHosts, updateScheduledTask, runScheduledTask, getScheduledTaskExecutions },
}))

import GlobalScheduledTasksView from './GlobalScheduledTasksView.vue'
import { signIn } from '../shared/auth/testing'
import { onPhone, openRowMenu } from '../shared/ui/testing'

const mountOpts = {
  global: {
    stubs: { 'router-link': { props: ['to'], template: '<a :href="to"><slot /></a>' } },
  },
}

function task(overrides: Record<string, unknown> = {}) {
  return {
    id: 't1', name: 'Update packages', host_id: 'h1', host_name: 'srv-web',
    module: 'apt', action: 'update', target: '', cron_expression: '0 3 * * *',
    enabled: true, payload: '',
    ...overrides,
  }
}

describe('GlobalScheduledTasksView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setLocale('fr')
    setActivePinia(createPinia())
    signIn('admin')
    getAllScheduledTasks.mockResolvedValue({ data: [] })
    getHosts.mockResolvedValue({ data: [] })
  })

  it('renders the translated header and empty state', async () => {
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()

    expect(wrapper.text()).toContain('Dashboard')
    expect(wrapper.text()).toContain('Tâches planifiées')
    expect(wrapper.text()).toContain('Nouvelle tâche')
    expect(wrapper.text()).toContain('Aucune tâche trouvée')
    expect(wrapper.text()).toContain('Cliquez sur « Nouvelle tâche » pour commencer.')
  })

  it('shows the no-task-configured hint for a viewer who cannot manage tasks', async () => {
    signIn('viewer')
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()
    expect(wrapper.text()).toContain('Aucune tâche configurée.')
  })

  it('renders the translated filter options and table headers with a translated task row', async () => {
    getAllScheduledTasks.mockResolvedValue({ data: [task()] })
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()

    expect(wrapper.text()).toContain('Tous les hôtes')
    expect(wrapper.text()).toContain('Tous les statuts')
    expect(wrapper.text()).toContain('Activées')
    expect(wrapper.text()).toContain('Hôte')
    expect(wrapper.text()).toContain('Module / Action')
    expect(wrapper.text()).toContain('Dernier résultat')
    expect(wrapper.text()).toContain('jamais')
  })

  it('shows the manual badge and dash for a manual-only task', async () => {
    getAllScheduledTasks.mockResolvedValue({
      data: [task({ cron_expression: '0 0 29 2 *', enabled: false })],
    })
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()
    expect(wrapper.text()).toContain('Manuel')
  })

  it('opens the create-task modal with translated labels', async () => {
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()
    await wrapper.find('button.btn-primary').trigger('click')

    expect(wrapper.text()).toContain('Nouvelle tâche planifiée')
    expect(wrapper.text()).toContain('Exécution manuelle uniquement')
    expect(wrapper.text()).toContain('Créer la tâche')
  })

  it('shows the translated delete-confirmation dialog', async () => {
    getAllScheduledTasks.mockResolvedValue({ data: [task()] })
    const dialog = useConfirmDialog()
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()

    wrapper.find('button.btn-ghost-danger').trigger('click')
    await flushPromises()
    expect(dialog.title.value).toBe('Supprimer la tâche')
    expect(dialog.message.value).toBe('Supprimer « Update packages » sur srv-web ?')
    dialog.onCancel()
  })

  it('translates to English when the locale is switched', async () => {
    setLocale('en')
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()

    expect(wrapper.text()).toContain('Scheduled tasks')
    expect(wrapper.text()).toContain('No task found')
    expect(wrapper.text()).toContain('Click "New task" to get started.')
  })

  it('filters the task list by host, module and status', async () => {
    getAllScheduledTasks.mockResolvedValue({
      data: [task(), task({ id: 't2', name: 'Restart docker', host_name: 'other-host', module: 'docker', enabled: false })],
    })
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()

    const [hostSelect, moduleSelect, statusSelect] = wrapper.findAll('select[data-test="tasks-filter"]')
    await hostSelect.setValue('srv-web')
    expect(wrapper.text()).toContain('Update packages')
    expect(wrapper.text()).not.toContain('Restart docker')

    await hostSelect.setValue('')
    await moduleSelect.setValue('docker')
    expect(wrapper.text()).toContain('Restart docker')
    expect(wrapper.text()).not.toContain('Update packages')

    await moduleSelect.setValue('')
    await statusSelect.setValue('disabled')
    expect(wrapper.text()).toContain('Restart docker')
    expect(wrapper.text()).not.toContain('Update packages')
  })

  it('selects all visible tasks and runs a bulk action', async () => {
    getAllScheduledTasks.mockResolvedValue({ data: [task(), task({ id: 't2', name: 'Other task' })] })
    updateScheduledTask.mockResolvedValue({})
    const dialog = useConfirmDialog()
    const wrapper = mount(GlobalScheduledTasksView, { ...mountOpts, attachTo: document.body })
    await flushPromises()

    await wrapper.find('[data-test="tasks-select-col"] input[type="checkbox"]').setValue(true)
    await flushPromises()
    expect(document.body.textContent).toContain('Désactiver')

    const bulkBar = document.querySelector('[role="toolbar"]') as HTMLElement
    const disableBtn = Array.from(bulkBar.querySelectorAll('button')).find((b) => b.textContent?.includes('Désactiver'))!
    disableBtn.click()
    await flushPromises()
    dialog.onConfirm()
    await flushPromises()
    expect(updateScheduledTask).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('toggles a task enabled state on confirmation', async () => {
    getAllScheduledTasks.mockResolvedValue({ data: [task()] })
    updateScheduledTask.mockResolvedValue({})
    const dialog = useConfirmDialog()
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()

    const box = wrapper.find('td[data-test="task-enabled"] input[type="checkbox"]')
    const p = box.trigger('click')
    await flushPromises()
    expect(dialog.title.value).toBe('Désactiver la tâche')
    // Still ticked while the answer is pending, and after a refusal.
    expect((box.element as HTMLInputElement).checked).toBe(true)
    dialog.onConfirm()
    await p
    await flushPromises()
    expect(updateScheduledTask).toHaveBeenCalled()
  })

  it('runs a task now', async () => {
    getAllScheduledTasks.mockResolvedValue({ data: [task()] })
    runScheduledTask.mockResolvedValue({ data: { command_id: 'c1' } })
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()

    await wrapper.find('button.btn-ghost-success').trigger('click')
    useConfirmDialog().onConfirm()
    await flushPromises()
    expect(runScheduledTask).toHaveBeenCalledWith('t1')
  })

  it('opens the edit modal pre-filled and saves via the composable', async () => {
    getAllScheduledTasks.mockResolvedValue({ data: [task()] })
    updateScheduledTask.mockResolvedValue({})
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()

    await wrapper.findAll('tbody button.btn-icon.btn-ghost-secondary')[1].trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Modifier la tâche')
    const nameInput = wrapper.find('.modal-dialog:not(.modal-lg) input[type="text"]')
    expect((nameInput.element as HTMLInputElement).value).toBe('Update packages')

    await wrapper.find('.modal-footer button.btn-primary').trigger('click')
    await flushPromises()
    expect(updateScheduledTask).toHaveBeenCalled()
  })

  it('opens the execution history modal and shows a translated empty state, then a row', async () => {
    getAllScheduledTasks.mockResolvedValue({ data: [task()] })
    getScheduledTaskExecutions.mockResolvedValueOnce({ data: [] })
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()

    await wrapper.find('tbody button.btn-icon.btn-ghost-secondary').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain("Aucune exécution enregistrée pour cette tâche.")

    await wrapper.find('.btn-close').trigger('click')
    getScheduledTaskExecutions.mockResolvedValueOnce({
      data: [{ id: 'e1', status: 'completed', started_at: '2026-01-01T00:00:00Z', ended_at: '2026-01-01T00:00:05Z', triggered_by: 'admin' }],
    })
    await wrapper.find('tbody button.btn-icon.btn-ghost-secondary').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Terminé')
    expect(wrapper.text()).toContain('admin')
  })
})

describe('GlobalScheduledTasksView — phone', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setLocale('fr')
    setActivePinia(createPinia())
    onPhone()
    getHosts.mockResolvedValue({ data: [] })
    getAllScheduledTasks.mockResolvedValue({ data: [task({ last_run_status: 'failed', next_run_at: '2030-01-02T03:00:00Z' })] })
  })
  afterEach(() => { vi.unstubAllGlobals() })

  it('runs the task from the menu of its row, and keeps the switch outside it', async () => {
    signIn('admin')
    runScheduledTask.mockResolvedValue({ data: { command_id: 'c1' } })
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()
    const row = wrapper.get('tbody tr')
    expect(row.text()).toContain('srv-web')
    expect(row.text()).toContain('Échoué')

    const menu = await openRowMenu(wrapper, 'Update packages')
    expect([...menu.keys()].at(-1)).toMatch(/Supprimer/)
    ;[...menu].find(([text]) => /Exécuter|Lancer/.test(text))![1].click()
    await flushPromises()
    useConfirmDialog().onConfirm()
    await flushPromises()
    expect(runScheduledTask).toHaveBeenCalledWith('t1')

    updateScheduledTask.mockResolvedValue({})
    await wrapper.get('.form-switch input').trigger('click')
    useConfirmDialog().onConfirm()
    await flushPromises()
    expect(updateScheduledTask).toHaveBeenCalled()
    wrapper.unmount()
  })

  it('leaves a viewer with the state and the history only', async () => {
    signIn('viewer')
    const wrapper = mount(GlobalScheduledTasksView, mountOpts)
    await flushPromises()
    expect(wrapper.find('.form-switch').exists()).toBe(false)
    expect(wrapper.get('tbody tr').text()).toContain('Activée')
    expect((await openRowMenu(wrapper, 'Update packages')).size).toBe(1)
    wrapper.unmount()
  })
})
