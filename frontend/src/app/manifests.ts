import type { ModuleManifest } from '../shared/module'

/** Every module present: adding or removing a folder is enough. */
export const manifests: readonly ModuleManifest[] = Object.values(
  import.meta.glob<ModuleManifest>('../modules/*/manifest.ts', { eager: true, import: 'default' }),
)
