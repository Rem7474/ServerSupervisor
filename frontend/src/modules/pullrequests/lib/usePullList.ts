import { computed, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import type { GitPullRequest } from '../../../types/generated'
import { compareStrings } from '../../../utils/formatters'
import { fixesSomething } from './pullrequests'

const SCOPES = ['all', 'bots', 'fixes', 'examine'] as const
type Scope = (typeof SCOPES)[number]

const KEPT: Record<Scope, (p: GitPullRequest) => boolean> = {
  all: () => true,
  bots: (p) => p.bot,
  fixes: fixesSomething,
  examine: (p) => p.to_examine,
}

const unique = (values: string[]): string[] => [...new Set(values.filter(Boolean))].sort((a, b) => compareStrings(a, b))

/**
 * The filters of the list, kept in the address. With exam, the list is narrowed
 * by what the examination says; otherwise by who opened the pull request.
 */
export function usePullList(pulls: Readonly<Ref<GitPullRequest[]>>, exam: Readonly<Ref<boolean>>) {
  const route = useRoute()
  const router = useRouter()
  const chosen = useQueryParam<Scope>('show', 'all', SCOPES)
  const scopes = computed<Scope[]>(() => (exam.value ? ['fixes', 'examine', 'all'] : ['all', 'bots']))
  // A shared link may name a filter this list does not offer.
  const scope = computed<Scope>({
    get: () => (scopes.value.includes(chosen.value) ? chosen.value : 'all'),
    set: (value) => { chosen.value = value },
  })
  const repository = useQueryParam<string>('repository', '')
  const author = useQueryParam<string>('author', '')

  // The chosen value stays listed even when nothing carries it any more.
  const repositories = computed(() => unique([...pulls.value.map((p) => p.repository), repository.value]))
  const authors = computed(() => unique([...pulls.value.map((p) => p.author), author.value]))
  const filtered = computed(() => scope.value !== 'all' || !!repository.value || !!author.value)
  const narrowed = computed(() => pulls.value.filter((p) =>
    (!repository.value || p.repository === repository.value)
    && (!author.value || p.author === author.value)))
  // The most urgent first, then the newest: the order they come in.
  const visible = computed(() => {
    const kept = narrowed.value.filter(KEPT[scope.value])
    return exam.value ? kept.sort((a, b) => compareStrings(a.priority || 'P9', b.priority || 'P9')) : kept
  })
  const count = (s: Scope): number => narrowed.value.filter(KEPT[s]).length

  // One navigation: three writes in a row would each start from the same address.
  function clear(): void {
    void router.replace({ query: { ...route.query, show: undefined, repository: undefined, author: undefined } })
  }

  return { scope, scopes, count, repository, author, repositories, authors, filtered, visible, clear }
}
