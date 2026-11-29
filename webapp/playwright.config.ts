import { defineConfig, devices } from '@playwright/test';

// Скриншоты экранов на моковых данных макета: npm run e2e (сначала npx playwright install chromium)
// или PW_CHANNEL=chrome npm run e2e — с уже установленным Google Chrome.
export default defineConfig({
  testDir: 'e2e',
  outputDir: 'e2e/.results',
  fullyParallel: true,
  reporter: 'list',
  use: {
    baseURL: 'http://localhost:4173',
    ...devices['iPhone 13'],
    browserName: 'chromium',
    channel: process.env.PW_CHANNEL || undefined,
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 2,
    timezoneId: 'Europe/Moscow',
    locale: 'ru-RU',
  },
  webServer: {
    command: 'npm run build && npx vite preview --port 4173 --strictPort',
    port: 4173,
    reuseExistingServer: true,
    timeout: 180_000,
  },
});
