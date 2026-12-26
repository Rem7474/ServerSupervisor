// Dependencies between the folders of src/ (docs/audit/02-architecture-cible.md,
// section 2.3): a module uses shared/ and itself, and another module through its
// public.ts only. Code that is not in a module yet stays importable from one.
import { dirname, posix, resolve, sep } from 'node:path'

/** Path below src/, without extension, or null outside of it. */
function inSource(path) {
  const parts = path.split(sep)
  const src = parts.lastIndexOf('src')
  return src < 0 ? null : posix.join(...parts.slice(src + 1)).replace(/\.(ts|js|vue)$/, '')
}

const moduleOf = (path) => /^modules\/([^/]+)\//.exec(path)?.[1]

/** Why `from` may not import `to` (paths below src/), or null when it may. */
export function forbiddenImport(from, to, isComponent = false) {
  const own = moduleOf(from)
  const target = moduleOf(to)
  if (target && target !== own) {
    if (from.startsWith('shared/')) return 'shared/ knows no module.'
    if (to !== `modules/${target}/public`) return `Use what modules/${target}/public.ts offers, or move the code to shared/.`
  }
  if (to.startsWith('app/') && (own || from.startsWith('shared/'))) return 'Only the shell knows app/: describe what the module adds in its manifest.ts.'
  if (own && isComponent && (to === `modules/${own}/api` || /^api(\/|$)/.test(to))) return 'A component reads and writes through queries.ts, not the API.'
  return null
}

export const moduleBoundaries = {
  meta: {
    type: 'problem',
    docs: { description: 'keep modules independent from each other' },
    schema: [],
  },
  create(context) {
    const file = context.filename
    const from = inSource(file)
    if (!from) return {}
    const check = (node) => {
      const source = node.source?.value
      if (typeof source !== 'string' || !source.startsWith('.')) return
      const to = inSource(resolve(dirname(file), source))
      const message = to && forbiddenImport(from, to, file.endsWith('.vue'))
      if (message) context.report({ node: node.source, message })
    }
    return {
      ImportDeclaration: check,
      ImportExpression: check,
      ExportNamedDeclaration: check,
      ExportAllDeclaration: check,
    }
  },
}
