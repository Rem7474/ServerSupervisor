import { i18n } from '../i18n'
import type { AptRepositoryProblem } from '../types/generated'
import { formatDateTime } from './formatters'

/** The repositories of a machine that cannot be relied on; empty when unknown. */
export function repositoryProblems(aptStatus: unknown): AptRepositoryProblem[] {
  return (aptStatus as { repositories?: { problems?: AptRepositoryProblem[] } } | null | undefined)?.repositories?.problems ?? []
}

function values(p: AptRepositoryProblem) {
  return {
    repository: p.repository,
    suite: p.suite,
    expected: p.expected ?? '',
    newSuite: p.new_suite ?? '',
    date: p.lists_updated_at ? formatDateTime(p.lists_updated_at) : '?',
  }
}

export function repositoryProblemDetail(p: AptRepositoryProblem): string {
  return i18n.global.t(`apt.repositories.detail.${p.kind}`, values(p))
}

/** What to do: the correction when there is one, the manual step otherwise. */
export function repositoryProblemAdvice(p: AptRepositoryProblem): string {
  return i18n.global.t(`apt.repositories.todo.${p.fix || p.kind}`, values(p))
}

export function repositoryFixLabel(p: AptRepositoryProblem): string {
  return i18n.global.t(`apt.repositories.fix.${p.fix}`, values(p))
}

export function repositoryChangeLine(change: { field: string; old: string; new: string }): string {
  return i18n.global.t('apt.repositories.changeLine', change)
}

/** What the confirmation shows: the repository, before and after. */
export function repositoryFixMessage(p: AptRepositoryProblem): string {
  const changes = (p.changes ?? []).map(repositoryChangeLine).join('\n')
  return i18n.global.t(`apt.repositories.confirm.${p.fix}`, { ...values(p), changes })
}

/** The name of an apt command as shown in a list of commands. */
export function aptCommandLabel(action: string | undefined): string {
  return action === 'repair_repository' ? i18n.global.t('apt.repositories.commandLabel') : `apt ${action ?? ''}`
}
