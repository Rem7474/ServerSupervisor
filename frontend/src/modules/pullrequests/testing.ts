import type { GitAccount, GitOverview, GitPullRequest, GitRepository } from '../../types/generated'

export const repository = (o: Partial<GitRepository> = {}): GitRepository => ({
  id: 'r1', account_id: 'a1', full_name: 'octo/app', private: false, claude_visible: true,
  html_url: 'https://github.com/octo/app', alerts_state: 'active', alerts_settings_url: '', last_error_reason: '', ...o,
})
export const account = (o: Partial<GitAccount> = {}): GitAccount => ({
  id: 'a1', name: 'octo', kind: 'token', installed: true, manage_url: '', last_error_reason: '', ...o,
})
export const overview = (o: Partial<GitOverview> = {}): GitOverview => ({
  accounts: [], repositories: [repository()], refreshing: false, public_url: window.location.origin, waiting: 0, ...o,
})
export const pull = (o: Partial<GitPullRequest> = {}): GitPullRequest => ({
  id: 1, repository_id: 'r1', repository: 'octo/app', number: 1, title: 'x', author: 'octo', bot: false, draft: false,
  ci_state: 'success', mergeable: 'mergeable', state: 'open', base_ref: 'main', head_ref: 'x', html_url: '',
  created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-01T00:00:00Z', updates_read: 'not_applicable', updates: [],
  head_sha: 'abc', claude_visible: true, to_examine: false, priority: '', ...o,
})
