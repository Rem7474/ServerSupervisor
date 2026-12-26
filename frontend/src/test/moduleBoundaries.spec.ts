import { Linter } from 'eslint'
import { describe, expect, it } from 'vitest'
import { moduleBoundaries } from '../../eslint-rules/module-boundaries.js'

function errors(file: string, code: string): string[] {
  return new Linter({ cwd: '/' }).verify(code, [{
    files: ['**/*.{ts,vue}'],
    plugins: { local: { rules: { 'module-boundaries': moduleBoundaries as never } } },
    rules: { 'local/module-boundaries': 'error' },
  }], `/repo/src/${file}`).map((m) => m.ruleId ?? m.message)
}

describe('module boundaries', () => {
  it.each([
    ['modules/docker/queries.ts', "import '../../shared/auth'"],
    ['modules/docker/views/DockerView.vue', "import '../queries'"],
    ['modules/docker/lib/a.ts', "import '../../hosts/public'"],
    ['modules/docker/lib/a.ts', "import '../../../components/EmptyState.vue'"],
    ['views/HostDetailView.vue', "import '../app/registry'"],
    ['modules/docker/queries.ts', "import './api'"],
  ])('%s may contain %s', (file, code) => expect(errors(file, code)).toEqual([]))

  it.each([
    ['modules/docker/lib/a.ts', "import '../../hosts/queries'"],
    ['modules/docker/lib/a.ts', "export { a } from '../../hosts/lib/b'"],
    ['modules/docker/manifest.ts', "const load = () => import('../hosts/views/HostView.vue')"],
    ['modules/docker/lib/a.ts', "import '../../../app/registry'"],
    ['shared/ui/a.ts', "import '../../modules/hosts/public'"],
    ['shared/ui/a.ts', "import '../../app/registry'"],
    ['views/HostDetailView.ts', "import '../modules/inventory/lib/a'"],
    ['modules/docker/views/DockerView.vue', "import '../api'"],
    ['modules/docker/views/DockerView.vue', "import '../../../api'"],
  ])('%s may not contain %s', (file, code) => expect(errors(file, code)).toEqual(['local/module-boundaries']))
})
