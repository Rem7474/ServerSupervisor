// Signing in normally leads to the dashboard. Two destinations are worth coming
// back to: the consent page, where an MCP client sends people, often signed out,
// and the card GitHub returns to with a one-time code. Both requests expire after
// ten minutes. Anything else is ignored, so a crafted login link cannot choose
// where a person lands.
const CONSENT = /^\/oauth\/consent\?request=[A-Za-z0-9_-]{1,128}$/
const GITHUB = /^\/settings\?tab=integrations(&(code|state|installation_id|setup_action)=[A-Za-z0-9_-]{1,128}){1,4}$/

export function safeReturnPath(raw: unknown): string | null {
  return typeof raw === 'string' && (CONSENT.test(raw) || GITHUB.test(raw)) ? raw : null
}

/** Query parameters that bring the person back to `path` after signing in. */
export function returnQuery(path: string): Record<string, string> {
  const safe = safeReturnPath(path)
  return safe ? { redirect: safe } : {}
}
