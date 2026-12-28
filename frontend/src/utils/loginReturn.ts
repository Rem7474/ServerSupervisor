// Signing in normally leads to the dashboard. The consent page is the one
// destination worth coming back to: an MCP client sends people there, often signed
// out, and its request expires after ten minutes. Anything else is ignored, so
// a crafted login link cannot choose where a person lands.
const CONSENT = /^\/oauth\/consent\?request=[A-Za-z0-9_-]{1,128}$/

export function safeReturnPath(raw: unknown): string | null {
  return typeof raw === 'string' && CONSENT.test(raw) ? raw : null
}

/** Query parameters that bring the person back to `path` after signing in. */
export function returnQuery(path: string): Record<string, string> {
  const safe = safeReturnPath(path)
  return safe ? { redirect: safe } : {}
}
