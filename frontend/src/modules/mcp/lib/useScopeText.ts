import { useI18n } from 'vue-i18n'
import { scopeKey } from './scopes'

/**
 * Words for a right. A right this version does not know is shown under its own
 * name rather than as a translation key.
 */
export function useScopeText() {
  const { t, te } = useI18n()
  const read = (kind: 'scopes' | 'scopeHints' | 'writeScopes' | 'writeHints', scope: string): string => {
    const key = `mcp.${kind}.${scopeKey(scope)}`
    return te(key) ? t(key) : ''
  }
  const isWrite = (scope: string): boolean => scope.endsWith(':write')
  return {
    name: (scope: string): string => read(isWrite(scope) ? 'writeScopes' : 'scopes', scope) || scope,
    hint: (scope: string): string => read(isWrite(scope) ? 'writeHints' : 'scopeHints', scope),
  }
}
