// Скриншоты экранов на моковых данных макета (?mock=1), ширина 390 px, светлая и тёмная тема
// Telegram. Запуск: npx playwright install chromium && npm run e2e.
// Результат: e2e/__screenshots__/<экран>-<тема>.png — прикладывать к PR рядом с макетом.
import { expect, test } from '@playwright/test';

const screens: { name: string; path: string; query?: string }[] = [
  { name: 'onboarding', path: '/onboarding', query: 'onboarding=1' },
  { name: 'today', path: '/' },
  { name: 'today-active', path: '/', query: 'active=1' },
  { name: 'record', path: '/record' },
  { name: 'quiet', path: '/quiet', query: 'active=1' },
  { name: 'calendar', path: '/calendar' },
  { name: 'dynamics', path: '/dynamics' },
  { name: 'settings', path: '/settings' },
  { name: 'kit', path: '/kit' },
  { name: 'notifications', path: '/notifications' },
  { name: 'empty-today', path: '/', query: 'empty=1' },
  { name: 'error', path: '/', query: 'fail=1' },
];

for (const theme of ['light', 'dark'] as const) {
  for (const s of screens) {
    test(`${s.name} ${theme}`, async ({ page }) => {
      const q = ['mock=1', `theme=${theme}`, s.query].filter(Boolean).join('&');
      await page.goto(`/?${q}#${s.path}`);
      await page.waitForLoadState('networkidle');
      await expect(page.locator('[aria-busy="true"]')).toHaveCount(0);
      // 3D-голова рисуется асинхронно — даём WebGL кадр.
      await page.waitForTimeout(400);
      await page.screenshot({
        path: `e2e/__screenshots__/${s.name}-${theme}.png`,
        fullPage: true,
        animations: 'disabled',
      });
    });
  }
}
