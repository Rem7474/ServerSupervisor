import { IconBatteryCharging } from '@tabler/icons-vue'
import { i18n } from '../../i18n'
import { queryClient } from '../../shared/data/queryClient'
import type { SearchItem } from '../../shared/module'
import { asUPSState } from './lib/ups'
import { upsListQuery } from './queries'

export async function searchItems(): Promise<SearchItem[]> {
  const list = await queryClient.fetchQuery(upsListQuery)
  return list.map((u) => ({
    key: u.id,
    label: u.description || u.name,
    sublabel: [i18n.global.t(`ups.state.${asUPSState(u.state)}`), u.model].filter(Boolean).join(' · '),
    icon: IconBatteryCharging,
    to: `/ups/${u.id}`,
    keywords: [u.name, u.manufacturer, u.connection_name],
  }))
}
