import { IconListDetails } from '@tabler/icons-vue'
import { i18n } from '../../i18n'
import { queryClient } from '../../shared/data/queryClient'
import type { SearchItem } from '../../shared/module'
import { asInventoryStatus, targetRoute } from './lib/inventory'
import { targetsQuery } from './queries'

/** The machines whose versions are read, found by name or system. */
export async function searchItems(): Promise<SearchItem[]> {
  const targets = await queryClient.fetchQuery(targetsQuery)
  return targets.map((x) => ({
    key: x.id,
    label: x.name,
    sublabel: [x.os, i18n.global.t(`inventory.status.${asInventoryStatus(x.status)}`)].filter(Boolean).join(' · '),
    icon: IconListDetails,
    to: targetRoute(x),
    keywords: [x.kernel],
  }))
}
