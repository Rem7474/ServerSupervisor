import { can } from '../../../shared/auth'

/** Where Nginx Proxy Manager is connected, for an account that can do it; empty for the others. */
export const npmSettingsAddress = (): string => (can('settings.manage') && can('npm.manage') ? '/settings?tab=integrations' : '')
