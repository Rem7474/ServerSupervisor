import { createHash } from 'node:crypto'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

/**
 * Gives the service worker of each build its own version: browsers compare that
 * file byte by byte, which is how an open page learns that a new version is out.
 * Two identical builds keep the same version (the bundle's file names are hashes).
 */
function stampServiceWorker() {
  return {
    name: 'stamp-service-worker',
    apply: 'build',
    writeBundle(options, bundle) {
      const version = createHash('sha256').update(Object.keys(bundle).sort().join()).digest('hex').slice(0, 12)
      const file = join(options.dir, 'service-worker.js')
      const source = readFileSync(file, 'utf8')
      if (!source.includes('__SW_VERSION__')) throw new Error('service-worker.js has no version to stamp')
      writeFileSync(file, source.replace('__SW_VERSION__', version))
    },
  }
}

export default defineConfig({
  plugins: [vue(), stampServiceWorker()],
  define: {
    // Set by the release build (server/Dockerfile); a local build has no version.
    __APP_VERSION__: JSON.stringify(process.env.APP_VERSION || 'dev'),
    // vue-i18n build flags: drop the Options-API path (this app is
    // `legacy: false`) and the devtools hooks from the production bundle.
    // Worth ~2.5 KB gzipped on vendor-vue.
    __VUE_I18N_FULL_INSTALL__: false,
    __VUE_I18N_LEGACY_API__: false,
    __INTLIFY_PROD_DEVTOOLS__: false,
  },
  server: {
    port: 3000,
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
        ws: true,
      },
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    // Tabler 1.6 themes through CSS light-dark(); lower targets make lightningcss
    // rewrite it into custom-property toggles that ignore data-bs-theme on <body>.
    cssTarget: ['chrome123', 'firefox120', 'safari17.5'],
    // No manualChunks: Rollup's default splitting respects the dynamic
    // import() boundaries that already exist in the codebase. The previous
    // manualChunks function grouped node_modules by package name, which
    // inadvertently pulled the Vue runtime into the 1.43 MB ApexCharts
    // chunk (because `id.includes('vue')` matched vue-related code before
    // the `vendor-vue` bucket was tested). That chunk was then
    // modulepreload'd in the entry, defeating the defineAsyncComponent in
    // apexChartTheme.ts and the IntersectionObserver in DashboardView.
    // The same mechanism pulled xterm.js into the entry via vendor-misc.
    // Measured impact: 3 126 KB → 1 420 KB brut, 779 KB → 316 KB gzip.
    chunkSizeWarningLimit: 900,
  },
})
