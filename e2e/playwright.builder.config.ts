import path from 'node:path'
import { defineConfig, devices } from '@playwright/test'
import { BASE_URL, DEMO_USERS, assertTestCluster } from './builder-env'

/**
 * Builder end-to-end tests (builder.spec.ts), and the phase-1 smoke tests (demo.spec.ts) on the same
 * throwaway environment: database apx_e2e on the test cluster (localhost:5433), `apx dev` on 127.0.0.1:8091
 * over a scratch copy of demo/app. builder.setup.ts builds and starts everything; see README.md.
 *
 *   npx --prefix e2e playwright test -c e2e/playwright.builder.config.ts [--project builder|demo]
 */

assertTestCluster()
// demo.spec.ts reads the demo users' passwords from the environment.
process.env.APX_DEMO_ADMIN_PASSWORD = DEMO_USERS.admin.password
process.env.APX_DEMO_VIEWER_PASSWORD = DEMO_USERS.viewer.password

export default defineConfig({
  testDir: __dirname,
  outputDir: path.join(__dirname, 'test-results'),
  globalSetup: path.join(__dirname, 'builder.setup.ts'),
  // One server and one database: one test at a time, in file order.
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: 0,
  timeout: 90_000,
  expect: { timeout: 10_000 },
  reporter: [['list']],
  use: {
    baseURL: BASE_URL,
    trace: 'retain-on-failure',
  },
  // With one worker the projects run in this order: demo.spec.ts runs after the builder tests changed the app
  // (P4_ITEM1 on the order form, pages 6-7, a nav entry); its assertions do not depend on those.
  projects: [
    { name: 'builder', testMatch: 'builder.spec.ts', use: { ...devices['Desktop Chrome'], viewport: { width: 1920, height: 1080 } } },
    { name: 'demo', testMatch: 'demo.spec.ts', use: { ...devices['Desktop Chrome'] } },
  ],
})
