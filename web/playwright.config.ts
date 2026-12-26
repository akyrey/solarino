import { defineConfig, devices } from '@playwright/test'

const address = '127.0.0.1:8091'

export default defineConfig({
  testDir: 'e2e',
  fullyParallel: true,
  forbidOnly: Boolean(process.env.CI),
  use: { baseURL: `http://${address}`, timezoneId: 'America/New_York' },
  projects: [
    { name: 'phone', use: { ...devices['Pixel 7'] } },
    { name: 'desktop', use: { ...devices['Desktop Chrome'], colorScheme: 'dark' } },
  ],
  webServer: {
    command: `go run ./cmd/demo -address ${address}`,
    cwd: '..',
    url: `http://${address}/healthz`,
    reuseExistingServer: false,
    timeout: 120_000,
  },
})
