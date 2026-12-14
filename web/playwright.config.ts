// E2E в браузере (этап 8). Запуск — task e2e (scripts/e2e.sh): скрипт поднимает временную базу и
// собирает фронтенд, а API и vite preview запускаются здесь, на своих портах.
import { defineConfig, devices } from '@playwright/test'

import { admin, adminState } from './e2e/env'

const apiPort = process.env.E2E_API_PORT ?? '18080'
const webPort = process.env.E2E_WEB_PORT ?? '4174'
const baseURL = `http://localhost:${webPort}`

export default defineConfig({
  testDir: './e2e',
  // Сценарии идут по порядку на одной базе: каждый заводит свои данные с уникальными именами.
  workers: 1,
  timeout: 120_000,
  expect: { timeout: 10_000 },
  reporter: [['list'], ['html', { open: 'never', outputFolder: 'e2e-report' }]],
  outputDir: 'e2e-results',
  use: {
    baseURL,
    locale: 'ru-RU',
    timezoneId: 'Asia/Almaty',
    actionTimeout: 15_000,
    navigationTimeout: 30_000,
    trace: 'retain-on-failure',
    video: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [
    { name: 'setup', testMatch: /\.setup\.ts$/, use: { ...devices['Desktop Chrome'] } },
    {
      name: 'chromium',
      testMatch: /\.spec\.ts$/,
      dependencies: ['setup'],
      use: { ...devices['Desktop Chrome'], storageState: adminState },
    },
  ],
  webServer: [
    {
      name: 'API',
      command: 'go run ./cmd/api',
      cwd: '..',
      url: `http://127.0.0.1:${apiPort}/healthz`,
      timeout: 180_000,
      reuseExistingServer: false,
      env: {
        DATABASE_URL: process.env.E2E_DATABASE_URL ?? '',
        HTTP_ADDR: `127.0.0.1:${apiPort}`,
        PUBLIC_URL: baseURL,
        COOKIE_SECURE: 'false',
        LOG_LEVEL: 'warn',
        INITIAL_ADMIN_LOGIN: admin.login,
        INITIAL_ADMIN_NAME: admin.name,
        INITIAL_ADMIN_PASSWORD: admin.password,
      },
    },
    {
      name: 'web',
      command: `npx vite preview --port ${webPort} --strictPort`,
      url: baseURL,
      timeout: 60_000,
      reuseExistingServer: false,
      env: { API_URL: `http://127.0.0.1:${apiPort}` },
    },
  ],
})
