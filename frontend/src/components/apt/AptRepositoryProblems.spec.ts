import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import AptRepositoryProblems from './AptRepositoryProblems.vue'
import { i18n } from '../../i18n'
import type { AptRepositoryProblem } from '../../types/generated'

const problems: AptRepositoryProblem[] = [
  { id: 'aaaaaaaaaaaaaaaa', kind: 'wrong_suite', repository: 'https://a.invalid/docker', suite: 'bionic', expected: 'jammy', new_suite: 'jammy', fix: 'replace_suite' },
  { id: 'bbbbbbbbbbbbbbbb', kind: 'network', repository: 'https://b.invalid', suite: 'jammy', message: 'Could not resolve host' },
]
const render = (canFix: boolean) => mount(AptRepositoryProblems, { props: { problems, canFix }, global: { plugins: [i18n] } })

describe('AptRepositoryProblems', () => {
  it('offers a button only for a problem that has a correction, and names it', async () => {
    const wrapper = render(true)
    const buttons = wrapper.findAll('button')
    expect(buttons).toHaveLength(1)
    await buttons[0]!.trigger('click')
    expect(wrapper.emitted('fix')).toEqual([[problems[0]]])
    expect(wrapper.text()).toContain('Could not resolve host')
  })

  it('offers nothing to an account that cannot run apt', () => {
    expect(render(false).find('button').exists()).toBe(false)
  })
})
