/** The rights of a scope string that open or change data; offline_access is not one. */
export const readScopes = (scope: string): string[] => scope.split(' ').filter((s) => s.endsWith(':read'))
export const writeScopes = (scope: string): string[] => scope.split(' ').filter((s) => s.endsWith(':write'))

/** Name of the data a right is about: `inventory:read` → `inventory`. */
export const scopeKey = (scope: string): string => scope.split(':')[0]

/** The read right a write right cannot go without. */
export const readOf = (scope: string): string => `${scopeKey(scope)}:read`

/**
 * The rights left checked once one box changes: what may be changed may be read,
 * so checking a write right checks its read one, and unchecking the latter
 * unchecks the former.
 */
export function toggleScope(accepted: readonly string[], asked: string, scope: string, checked: boolean): string[] {
  const next = new Set(accepted)
  const isWrite = scope.endsWith(':write')
  const linked = isWrite ? readOf(scope) : `${scopeKey(scope)}:write`
  if (checked) {
    next.add(scope)
    if (isWrite && readScopes(asked).includes(linked)) next.add(linked)
  } else {
    next.delete(scope)
    if (!isWrite) next.delete(linked)
  }
  return [...next]
}
