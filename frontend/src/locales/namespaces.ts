export type Messages = Record<string, unknown>

/** `…/inventory.json` holds the keys `inventory.*`, wherever the file is. */
export function byNamespace(files: Record<string, Messages>): Record<string, Messages> {
  const messages: Record<string, Messages> = {}
  for (const [path, content] of Object.entries(files)) {
    const namespace = path.slice(path.lastIndexOf('/') + 1, -'.json'.length)
    if (namespace in messages) throw new Error(`[i18n] two files define "${namespace}": ${path}`)
    messages[namespace] = content
  }
  return messages
}
