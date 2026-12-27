import { describe, expect, it } from 'vitest'
import type { AptRepositoryProblem } from '../types/generated'
import { repositoryFixMessage, repositoryProblemAdvice, repositoryProblems } from './aptRepositories'

const base: AptRepositoryProblem = { id: '0123456789abcdef', kind: 'wrong_suite', repository: 'https://a.invalid/x', suite: 'bionic', expected: 'jammy' }

describe('apt repository problems', () => {
  it('reads nothing from a host whose agent says nothing', () => {
    expect(repositoryProblems(null)).toEqual([])
    expect(repositoryProblems({ pending_packages: 3 })).toEqual([])
    expect(repositoryProblems({ repositories: { problems: [base] } })).toEqual([base])
  })

  it('tells the correction when there is one, the manual step otherwise', () => {
    expect(repositoryProblemAdvice({ ...base, fix: 'replace_suite', new_suite: 'jammy' })).toContain('jammy')
    expect(repositoryProblemAdvice({ ...base, fix: 'disable' })).not.toEqual(repositoryProblemAdvice(base))
  })

  it('shows before and after in the confirmation', () => {
    const replace = repositoryFixMessage({ ...base, fix: 'replace_suite', new_suite: 'jammy-updates' })
    expect(replace).toContain('bionic')
    expect(replace).toContain('jammy-updates')
    const accept = repositoryFixMessage({ ...base, kind: 'release_info_changed', fix: 'accept_release_info', changes: [{ field: 'Label', old: 'PPA for PHP', new: 'PPA for PHP (deprecated)' }] })
    expect(accept).toContain('Label')
    expect(accept).toContain('PPA for PHP (deprecated)')
  })
})
