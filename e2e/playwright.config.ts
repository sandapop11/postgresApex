import path from 'node:path'
import { defineConfig, devices } from '@playwright/test'

/**
 * End-to-end smoke tests against the demo workspace (see README.md).
 * Needs the demo set up by scripts/demo-setup.ps1 and the same environment as `apx serve`
 * (APX_DSN, APX_WORKSPACE_SECRET, ...), plus APX_DEMO_ADMIN_PASSWORD / APX_DEMO_VIEWER_PASSWORD.
 * An already running server on APX_LISTEN is reused; otherwise the web UI is built and
 * `go run ./cmd/apx serve` is started from the repository root.
 */

// APX_LISTEN is a Go listen address (":8080", "127.0.0.1:8080", "localhost:8080").
function baseURL(): string {
  const listen = process.env.APX_LISTEN || ':8080'
  const i = listen.lastIndexOf(':')
  const host = i <= 0 ? 'localhost' : listen.slice(0, i).replace(/^0\.0\.0\.0$|^\[::\]$/, 'localhost')
  const port = i < 0 ? listen : listen.slice(i + 1)
  return `http://${host}:${port}`
}

for (const v of ['APX_DEMO_ADMIN_PASSWORD', 'APX_DEMO_VIEWER_PASSWORD']) {
  if (!process.env[v]) throw new Error(`${v} must be set to the demo user's password (see README.md)`)
}

const url = baseURL()

export default defineConfig({
  // Absolute paths: the config is also loaded through ../playwright.config.ts.
  testDir: __dirname,
  // builder.spec.ts needs `apx dev` on the test database: playwright.builder.config.ts.
  testMatch: 'demo.spec.ts',
  outputDir: path.join(__dirname, 'test-results'),
  // The tests share one database; run them one at a time, in file order.
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: 0,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: [['list']],
  use: {
    baseURL: url,
    trace: 'retain-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: {
    // web/public/.gitkeep is copied into web/dist by the build, so the tracked placeholder survives.
    command: 'npm --prefix web run build && go run ./cmd/apx serve',
    cwd: path.join(__dirname, '..'),
    url: `${url}/w/demo/login`,
    reuseExistingServer: true,
    timeout: 300_000,
    stdout: 'ignore',
    stderr: 'pipe',
  },
})
