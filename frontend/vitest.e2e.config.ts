import { defineConfig } from 'vitest/config'

// End-to-end tests: a real Chromium against a running DEMO_MODE stack seeded
// with cmd/seed-demo (docker-compose.demo.yml). BASE_URL selects the server.
// Files: e2e/**/*.e2e.ts. Run via `npm run test:e2e`.
export default defineConfig({
  test: {
    include: ['e2e/**/*.e2e.ts'],
    globalSetup: ['e2e/setup.ts'],
    testTimeout: 60_000,
    hookTimeout: 60_000,
  },
})
