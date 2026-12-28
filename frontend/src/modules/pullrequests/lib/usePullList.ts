import { computed, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQueryParam } from '../../../shared/lib/useQueryParam'
import type { GitPullRequest } from '../../../types/generated'
import { compareStrings } from '../../../utils/formatters'

const SCOPES = ['all', 'bots'] as const
type Scope = (typeof SCOPES)[number]

const unique = (values: string[]): string[] => [...new Set(values.filter(Boolean))].sort((a, b) => compareStrings(a, b))

/** The filters of the list, kept in the address. */
export function usePullList(pulls: Readonly<Ref<GitPullRequest[]>>) {
  const route = useRoute()
  const router = useRouter()
  const scope = useQueryParam<Scope>('show', 'all', SCOPES)
  const repository = useQueryParam<string>('repository', '')
  const author = useQueryParam<string>('author', '')

  // The chosen value stays listed even when nothing carries it any more.
  const repositories = computed(() => unique([...pulls.value.map((p) => p.repository), repository.value]))
  const authors = computed(() => unique([...pulls.value.map((p) => p.author), author.value]))
  const filtered = computed(() => scope.value !== 'all' || !!repository.value || !!author.value)
  const visible = computed(() => pulls.value.filter((p) =>
    (scope.value === 'all' || p.bot)
    && (!repository.value || p.repository === repository.value)
    && (!author.value || p.author === author.value)))

  // One navigation: three writes in a row would each start from the same address.
  function clear(): void {
    void router.replace({ query: { ...route.query, show: undefined, repository: undefined, author: undefined } })
  }

  return { scope, repository, author, repositories, authors, filtered, visible, clear }
}
