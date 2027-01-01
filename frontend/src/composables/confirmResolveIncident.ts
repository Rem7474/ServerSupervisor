import { useConfirmDialog } from './useConfirmDialog'
import { i18n } from '../i18n'
import { notificationTitle } from '../utils/incidentFormat'
import type { NotificationItem } from '../types/generated'

/** A closed incident cannot be reopened: name it before closing it. */
export function confirmResolveIncident(item: NotificationItem): Promise<boolean> {
  return useConfirmDialog().confirm({
    title: i18n.global.t('alerts.resolveConfirmTitle'),
    message: i18n.global.t('alerts.resolveConfirmMessage', {
      rule: notificationTitle(item),
      host: item.host_name || i18n.global.t('alerts.warRoomUnknownSource'),
    }),
    okLabel: i18n.global.t('alerts.resolveConfirmOk'),
  })
}
