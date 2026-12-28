import { IconShieldSearch } from '@tabler/icons-vue'
import { i18n } from '../../i18n'
import { can } from '../../shared/auth'
import { queryClient } from '../../shared/data/queryClient'
import type { SearchItem } from '../../shared/module'
import { shownStatus, sortItems } from './lib/vulnwatch'
import { itemsQuery } from './queries'

/** Vulnerabilities, found by product or identifier. */
export async function searchItems(): Promise<SearchItem[]> {
  if (!can('vulnwatch.read')) return []
  const items = await queryClient.fetchQuery(itemsQuery)
  return sortItems(items).map((v) => ({
    key: String(v.id),
    label: v.product,
    sublabel: [v.priority, i18n.global.t(`vulnwatch.status.${shownStatus(v)}`), v.identifiers[0]].filter(Boolean).join(' · '),
    icon: IconShieldSearch,
    to: `/security/watch?item=${v.id}`,
    keywords: v.identifiers,
  }))
}
