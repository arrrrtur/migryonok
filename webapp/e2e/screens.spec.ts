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
  { name: 'visit', path: '/visit' },
  { name: 'midas', path: '/midas' },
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
        fullPage: !process.env.VIEWPORT_ONLY,
        animations: 'disabled',
      });
    });
  }
}

// Отдельный кадр 3D-головы с отмеченными зонами: касания по центру (лоб) и сбоку.
for (const theme of ['light', 'dark'] as const) {
  test(`record-head ${theme}`, async ({ page }) => {
    await page.goto(`/?mock=1&theme=${theme}#/record`);
    const head = page.locator('.h3c');
    await head.waitFor();
    await page.waitForTimeout(600);
    const box = (await head.boundingBox())!;
    await page.mouse.click(box.x + box.width / 2, box.y + box.height * 0.3);
    await page.mouse.click(box.x + box.width / 2, box.y + box.height * 0.3);
    await page.mouse.click(box.x + box.width * 0.62, box.y + box.height * 0.42);
    await page.waitForTimeout(300);
    await page.locator('.card.h3').screenshot({ path: `e2e/__screenshots__/record-head-${theme}.png` });
  });
}

// Шторка «Принял таблетку» на главной при идущем приступе.
for (const theme of ['light', 'dark'] as const) {
  test(`today-pill-sheet ${theme}`, async ({ page }) => {
    await page.goto(`/?mock=1&theme=${theme}&active=1#/`);
    await page.getByRole('button', { name: 'Принял таблетку' }).click();
    await expect(page.getByRole('dialog', { name: 'Какую таблетку приняли?' })).toBeVisible();
    await page.screenshot({ path: `e2e/__screenshots__/today-pill-sheet-${theme}.png`, animations: 'disabled' });
  });
}

test('приём таблетки с главной попадает в приступ', async ({ page }) => {
  await page.goto('/?mock=1&active=1#/');
  await page.getByRole('button', { name: 'Принял таблетку' }).click();
  await page.getByRole('dialog').getByRole('button', { name: /Ибупрофен/ }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(page.locator('.taken').filter({ hasText: 'Ибупрофен 400 мг в' })).toBeVisible();
});

// Telegram открывает Mini App с параметрами запуска в хеше: роутер не должен принять их за путь.
// TelegramWebviewProxy — мост, который мобильный Telegram добавляет в WebView.
test.beforeEach(async ({ page }, info) => {
  if (!/Telegram/.test(info.title)) return;
  await page.addInitScript(() => {
    (window as unknown as { TelegramWebviewProxy: unknown }).TelegramWebviewProxy = { postEvent() {} };
  });
});

test('открытие из Telegram с параметрами в хеше', async ({ page }) => {
  const user = encodeURIComponent(JSON.stringify({ id: 1, first_name: 'Артур' }));
  const data = encodeURIComponent(`user=${user}&auth_date=${Math.floor(Date.now() / 1000)}&hash=x&signature=x`);
  const theme = encodeURIComponent(JSON.stringify({ bg_color: '#ffffff', text_color: '#000000' }));
  await page.goto(`/?mock=1#tgWebAppData=${data}&tgWebAppVersion=9.6&tgWebAppPlatform=tdesktop&tgWebAppThemeParams=${theme}`);
  await expect(page.getByRole('button', { name: 'Болит сейчас' })).toBeVisible();
  expect(new URL(page.url()).hash).toBe('#/');
  // Перезагрузка внутри Telegram: параметры уже в sessionStorage.
  await page.reload();
  await expect(page.getByRole('button', { name: 'Болит сейчас' })).toBeVisible();
});

test('неизвестный путь ведёт на главную', async ({ page }) => {
  await page.goto('/?mock=1#/nope');
  await expect(page.getByRole('button', { name: 'Болит сейчас' })).toBeVisible();
});

test('экран «К врачу»: вопрос, ссылка и MIDAS', async ({ page }) => {
  await page.goto('/?mock=1#/visit');
  await page.getByRole('button', { name: '+ Вопрос' }).click();
  await page.getByPlaceholder('Ваш вопрос врачу').fill('Нужна ли МРТ?');
  await page.getByRole('button', { name: 'Добавить' }).click();
  await expect(page.getByRole('checkbox', { name: 'Нужна ли МРТ?' })).toBeVisible();
  await page.getByRole('checkbox', { name: 'Нужна ли МРТ?' }).click();
  await page.getByRole('button', { name: 'Убрать отмеченные' }).click();
  await expect(page.getByRole('checkbox', { name: 'Нужна ли МРТ?' })).toHaveCount(0);

  await page.getByRole('button', { name: /Ссылка на 7 дней/ }).click();
  await expect(page.getByText(/Ссылка действует до/)).toBeVisible();

  await page.getByRole('button', { name: 'Пройти опросник' }).click();
  for (let i = 0; i < 4; i++) {
    await page.getByRole('button', { name: 'Больше' }).click();
    await page.getByRole('button', { name: 'Дальше' }).click();
  }
  await page.getByRole('button', { name: 'Сохранить' }).click();
  await expect(page.locator('.midas-done .display')).toHaveText('4 балла');
  await expect(page.locator('.midas-prev')).toContainText('21 балл');
});
