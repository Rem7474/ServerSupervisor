/** The rights of a scope string that open data; offline_access is not one. */
export const dataScopes = (scope: string): string[] => scope.split(' ').filter((s) => s.endsWith(':read'))

/** Key of a right in the translations: `inventory:read` → `inventory`. */
export const scopeKey = (scope: string): string => scope.split(':')[0]
