// Скриншоты экранов на моковых данных макета (?mock=1), ширина 390 px, светлая и тёмная тема
// Telegram. Запуск: npx playwright install chromium && npm run e2e.
// Результат: e2e/__screenshots__/<экран>-<тема>.png — прикладывать к PR рядом с макетом.
import { expect, test, type Page } from '@playwright/test';

/** Черновик записи «Сегодня 14:20, сила 6, суматриптан» в localStorage (как после закрытия). */
const draftSeed = {
  'mg.draft': {
    saved_at: '2026-11-29T11:25:00Z', client_id: '8a3f2c1e-5b7d-4e9a-a1c2-3d4e5f6a7b8c',
    form: {
      intensity: 6, zones: [], side: null, radiates: [], character: [], triggers: [], symptoms: [], impact: null,
      auraTypes: [], auraDuration: null, auraTiming: null, bucket: 'ongoing', start: '2026-11-29T14:20',
      stillHurts: true, meds: { 1: { qty: 1, time: '14:25' } }, note: '',
    },
  },
};

/** Запись в очереди без сети: приступ в 14:20. */
const outboxSeed = {
  'mg.outbox': [{
    client_id: '0b1c2d3e-4f5a-4b6c-8d7e-9f0a1b2c3d4e', queued_at: '2026-11-29T11:21:00Z',
    body: { intensity: 6, client_id: '0b1c2d3e-4f5a-4b6c-8d7e-9f0a1b2c3d4e', started_at: '2026-11-29T11:20:00Z' },
  }],
};

/** Записи, которые сервер не принял: конец раньше начала. */
const rejectedSeed = {
  'mg.outbox': [{
    ...outboxSeed['mg.outbox'][0], rejected: true,
    body: { ...outboxSeed['mg.outbox'][0].body, duration_bucket: '1to4h', ended_at: '2026-11-29T10:20:00Z' },
  }],
};

/** Замер, который сервер не принял: приступ уже закончен в чате. */
const rejectedMarkSeed = {
  'mg.outbox': {
    ids: {},
    ops: [{ kind: 'reading', key: '1b1c2d3e-4f5a-4b6c-8d7e-9f0a1b2c3d4e', at: '2026-11-29T11:20:00Z', attack: 1, intensity: 7, rejected: true }],
  },
};

const screens: { name: string; path: string; query?: string; storage?: Record<string, unknown> }[] = [
  { name: 'onboarding', path: '/onboarding', query: 'onboarding=1' },
  { name: 'today-consent', path: '/', query: 'consent=1' },
  { name: 'today', path: '/' },
  { name: 'today-active', path: '/', query: 'active=1' },
  { name: 'today-stale', path: '/', query: 'stale=1' },
  { name: 'today-unfinished', path: '/', query: 'unfinished=1' },
  { name: 'today-draft', path: '/', storage: draftSeed },
  { name: 'today-offline', path: '/', query: 'offline=1', storage: outboxSeed },
  { name: 'today-rejected', path: '/', storage: rejectedSeed },
  { name: 'today-rejected-mark', path: '/', storage: rejectedMarkSeed },
  { name: 'record', path: '/record' },
  { name: 'record-past', path: '/record?date=2026-11-25' },
  { name: 'record-ask-draft', path: '/record', storage: draftSeed },
  { name: 'record-rejected', path: '/record?outbox=0b1c2d3e-4f5a-4b6c-8d7e-9f0a1b2c3d4e', storage: rejectedSeed },
  { name: 'insights-short', path: '/insights', query: 'short=1' },
  { name: 'quiet', path: '/quiet', query: 'active=1' },
  { name: 'calendar', path: '/calendar' },
  { name: 'insights', path: '/insights' },
  { name: 'calendar-cycle', path: '/calendar', query: 'cycle=1' },
  { name: 'insights-cycle', path: '/insights', query: 'cycle=1' },
  { name: 'settings', path: '/settings' },
  { name: 'kit', path: '/kit' },
  { name: 'kit-preventive', path: '/kit/5' },
  { name: 'notifications', path: '/notifications' },
  { name: 'doctor', path: '/doctor' },
  { name: 'doctor-month', path: '/doctor?p=1m' },
  { name: 'doctor-year', path: '/doctor?p=1y' },
  { name: 'doctor-short', path: '/doctor', query: 'short=1' },
  { name: 'doctor-empty', path: '/doctor', query: 'empty=1' },
  { name: 'visit', path: '/visit' },
  { name: 'midas', path: '/midas' },
  { name: 'empty-today', path: '/', query: 'empty=1' },
  { name: 'error', path: '/', query: 'fail=1' },
];

for (const theme of ['light', 'dark'] as const) {
  for (const s of screens) {
    test(`${s.name} ${theme}`, async ({ page }) => {
      const q = ['mock=1', `theme=${theme}`, s.query].filter(Boolean).join('&');
      if (s.storage) {
        await page.addInitScript((seed) => {
          for (const [k, v] of Object.entries(seed)) localStorage.setItem(k, JSON.stringify(v));
        }, s.storage);
      }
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
    await page.getByRole('button', { name: 'Дальше' }).click();
    const head = page.locator('.h3c');
    await head.waitFor();
    await page.waitForTimeout(600);
    const box = (await head.boundingBox())!;
    await page.mouse.click(box.x + box.width / 2, box.y + box.height * 0.3);
    await page.mouse.click(box.x + box.width / 2, box.y + box.height * 0.3);
    await page.mouse.click(box.x + box.width * 0.62, box.y + box.height * 0.42);
    await page.waitForTimeout(300);
    await expect(page.getByRole('button', { name: 'Дальше', exact: true })).toBeVisible();
    await page.screenshot({ path: `e2e/__screenshots__/record-head-${theme}.png`, fullPage: true });
    await page.getByRole('button', { name: 'Дальше' }).click();
    await expect(page.getByRole('heading', { name: 'Приняли лекарство?' })).toBeVisible();
    await page.screenshot({ path: `e2e/__screenshots__/record-meds-${theme}.png`, fullPage: true });
  });
}

// Свёрнутые блоки сохранённой записи: миниатюра головы с зонами и сводка «Подробнее о боли»,
// затем раскрытые подробности.
for (const theme of ['light', 'dark'] as const) {
  test(`record-compact ${theme}`, async ({ page }) => {
    await page.goto(`/?mock=1&theme=${theme}#/`);
    await page.locator('.cell').first().click();
    await expect(page.getByRole('button', { name: 'Изменить на голове' })).toBeVisible();
    await page.waitForLoadState('networkidle');
    await expect(page.locator('[aria-busy="true"]')).toHaveCount(0);
    await page.waitForTimeout(400);
    await page.screenshot({
      path: `e2e/__screenshots__/record-compact-${theme}.png`, fullPage: true, animations: 'disabled',
    });
    await page.getByRole('button', { name: /Подробнее о боли/ }).click();
    await expect(page.getByRole('radiogroup', { name: 'Длительность' })).toBeVisible();
    await page.screenshot({
      path: `e2e/__screenshots__/record-details-${theme}.png`, fullPage: true, animations: 'disabled',
    });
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

// «Прошло» на главной: шторка «Когда прошло?»; линия приступа видна и в его записи.
for (const theme of ['light', 'dark'] as const) {
  test(`today-end-sheet ${theme}`, async ({ page }) => {
    await page.goto(`/?mock=1&theme=${theme}&active=1#/`);
    await page.getByRole('button', { name: 'Прошло', exact: true }).click();
    const sheet = page.getByRole('dialog', { name: 'Когда прошло?' });
    // Последний замер был в 18:00, сейчас 18:40: «Час назад» не подходит.
    await expect(sheet.getByRole('button', { name: '30 минут назад' })).toBeVisible();
    await expect(sheet.getByRole('button', { name: 'Час назад' })).toHaveCount(0);
    await page.screenshot({ path: `e2e/__screenshots__/today-end-sheet-${theme}.png`, animations: 'disabled' });
    await sheet.getByLabel('Другое время').fill('2026-11-29T15:00');
    await expect(sheet.getByRole('alert')).toHaveText('Конец раньше начала');
    await sheet.getByRole('button', { name: '30 минут назад' }).click();
    await expect(page.getByRole('button', { name: 'Болит сейчас' })).toBeVisible();
    await page.locator('.cell').first().click();
    await expect(page.getByRole('img', { name: /Сила боли по времени: 16:10 — 4/ })).toBeVisible();
  });
}

test('замер на главной меняет силу сейчас, ноль ведёт к «Когда прошло?»', async ({ page }) => {
  await page.goto('/?mock=1&active=1#/');
  await expect(page.getByRole('button', { name: 'Болит сейчас' })).toHaveCount(0);
  await page.getByRole('slider', { name: 'Сила боли сейчас' }).fill('3');
  await page.getByRole('button', { name: 'Записать 3' }).click();
  await expect(page.locator('.live-now')).toHaveText('3');
  await expect(page.getByRole('img', { name: /18:00 — 6, 18:40 — 3/ })).toBeVisible();
  await page.getByRole('slider', { name: 'Сила боли сейчас' }).fill('0');
  await page.getByRole('button', { name: 'Прошло', exact: true }).first().click();
  await page.getByRole('dialog').getByRole('button', { name: 'Сейчас' }).click();
  await expect(page.getByRole('button', { name: 'Болит сейчас' })).toBeVisible();
  // В списке сила приступа — самая сильная боль.
  await expect(page.locator('.cell .dot').first()).toHaveText('7');
});

test('«Помогло?» на главной записывает ответ', async ({ page }) => {
  await page.goto('/?mock=1&active=1#/');
  await page.getByRole('button', { name: 'Частично' }).click();
  await expect(page.getByText('помогло частично')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Частично' })).toHaveCount(0);
});

test('забытый приступ: «Ещё болит» возвращает обычный вид', async ({ page }) => {
  await page.goto('/?mock=1&stale=1#/');
  await page.getByRole('button', { name: 'Ещё болит' }).click();
  await expect(page.getByText('Как сейчас?')).toBeVisible();
});

test('закрылся без конца: «Не помню» убирает вопрос', async ({ page }) => {
  await page.goto('/?mock=1&unfinished=1#/');
  await page.getByRole('button', { name: 'Не помню' }).click();
  await expect(page.getByText('Когда прошёл приступ?')).toHaveCount(0);
});

test('приступ закрылся без конца: «На следующий день» добавляет день боли', async ({ page }) => {
  await page.goto('/?mock=1&unfinished=1#/');
  await expect(page.locator('.week b.p')).toHaveCount(4);
  await page.getByRole('button', { name: /На следующий день/ }).click();
  await expect(page.getByText('Когда прошёл приступ?')).toHaveCount(0);
  await expect(page.locator('.week b.p')).toHaveCount(5);
});

test('лекарство без приступа считается, «Отменить» его удаляет', async ({ page }) => {
  await page.goto('/?mock=1&empty=1#/');
  await expect(page.getByText('Обезболивающих не было')).toBeVisible();
  await page.getByRole('button', { name: 'Принял лекарство' }).click();
  await page.getByRole('dialog').getByRole('button', { name: /Ибупрофен/ }).click();
  await expect(page.getByText('1 день с обезболивающим')).toBeVisible();
  await page.getByRole('button', { name: 'Отменить' }).click();
  await expect(page.getByText('Обезболивающих не было')).toBeVisible();
});

// Подробности ауры раскрываются по чипу «Аура»; затяжная аура показывает предупреждение.
for (const theme of ['light', 'dark'] as const) {
  test(`record-aura ${theme}`, async ({ page }) => {
    await page.goto(`/?mock=1&theme=${theme}#/`);
    await page.locator('.cell').first().click();
    await page.getByRole('radio', { name: 'С трудом' }).click();
    const symptoms = page.getByRole('group', { name: 'Сопутствующее' });
    await symptoms.getByRole('button', { name: 'Рвота' }).click();
    await expect(page.getByRole('radiogroup', { name: 'Сколько длилась' })).toHaveCount(0);
    await symptoms.getByRole('button', { name: 'Аура' }).click();
    await page.getByRole('group', { name: 'Какая была аура' }).getByRole('button', { name: /Зрение/ }).click();
    await page.getByRole('radio', { name: 'До боли' }).click();
    await expect(page.getByRole('alert')).toHaveCount(0);
    await page.getByRole('radio', { name: 'Больше часа' }).click();
    await expect(page.getByRole('alert')).toBeVisible();
    // Кадр от «Как боль мешала делам» до предупреждения, в координатах страницы.
    const top = (el: Element) => el.getBoundingClientRect().top + window.scrollY;
    const y0 = await page.getByText('Как боль мешала делам').evaluate(top);
    const alert = page.getByRole('alert');
    const y1 = (await alert.evaluate(top)) + (await alert.evaluate((el) => el.getBoundingClientRect().height));
    await page.screenshot({
      path: `e2e/__screenshots__/record-aura-${theme}.png`, fullPage: true, animations: 'disabled',
      clip: { x: 0, y: y0 - 8, width: 390, height: y1 - y0 + 16 },
    });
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

test('подготовка к приёму: вопрос и MIDAS', async ({ page }) => {
  await page.goto('/?mock=1#/visit');
  await page.getByRole('button', { name: '+ Вопрос' }).click();
  await page.getByPlaceholder('Ваш вопрос врачу').fill('Нужна ли МРТ?');
  await page.getByRole('button', { name: 'Добавить' }).click();
  await expect(page.getByRole('checkbox', { name: 'Нужна ли МРТ?' })).toBeVisible();
  await page.getByRole('checkbox', { name: 'Нужна ли МРТ?' }).click();
  await page.getByRole('button', { name: 'Убрать отмеченные' }).click();
  await expect(page.getByRole('checkbox', { name: 'Нужна ли МРТ?' })).toHaveCount(0);

  await page.getByRole('button', { name: 'Пройти опросник' }).click();
  for (let i = 0; i < 4; i++) {
    await page.getByRole('button', { name: 'Больше' }).click();
    await page.getByRole('button', { name: 'Дальше' }).click();
  }
  await page.getByRole('button', { name: 'Сохранить' }).click();
  await expect(page.locator('.midas-done .display')).toHaveText('4 балла');
  await expect(page.locator('.midas-prev')).toContainText('21 балл');
});

test('врачу: период меняет отчёт, ссылка за выбранный период, таблицы', async ({ page }) => {
  await page.goto('/?mock=1#/');
  await page.getByRole('link', { name: 'Врачу' }).click();
  await expect(page.getByRole('radio', { name: '3 месяца' })).toBeChecked();
  await expect(page.getByText(/^30 августа 2026 – 29 ноября 2026/)).toBeVisible();
  await page.getByRole('radio', { name: 'Месяц', exact: true }).click();
  await expect(page.getByText(/^30 октября 2026 – 29 ноября 2026/)).toBeVisible();

  await page.getByRole('button', { name: /Ссылка на 7 дней/ }).click();
  await expect(page.getByText(/Ссылка на отчёт за месяц действует до/)).toBeVisible();
  await page.getByRole('button', { name: /Таблицы CSV/ }).click();
  await expect(page.getByText('Таблицы отправлены в чат с ботом')).toBeVisible();

  // Выбор периода остаётся после вложенного экрана.
  await page.getByRole('button', { name: /Подготовка к приёму/ }).click();
  await page.getByRole('button', { name: /Назад/ }).click();
  await expect(page.getByRole('radio', { name: 'Месяц', exact: true })).toBeChecked();
  await page.getByRole('button', { name: 'Отправить PDF в чат' }).click();
  await expect(page.getByText('Отчёт отправлен в чат с ботом')).toBeVisible();
});

test('аптечка: «Принять» без приступа и «Отменить», объяснение порога', async ({ page }) => {
  await page.goto('/?mock=1#/kit');
  await expect(page.getByText('7 дней с обезболивающим', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Принять: Парацетамол' }).click();
  await expect(page.getByText('8 дней с обезболивающим', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Отменить' }).click();
  await expect(page.getByText('7 дней с обезболивающим', { exact: true })).toBeVisible();
  await page.locator('.gauge').click();
  await expect(page.getByRole('dialog', { name: 'Почему здесь порог' })).toBeVisible();
});

test('настройки открываются с главной', async ({ page }) => {
  await page.goto('/?mock=1#/');
  await page.getByRole('button', { name: 'Настройки' }).click();
  await expect(page.getByRole('heading', { name: 'Настройки' })).toBeVisible();
  await page.getByRole('button', { name: /Назад/ }).click();
  await expect(page.getByRole('button', { name: 'Болит сейчас' })).toBeVisible();
});

test('отметка начала месячных ставится и снимается на выбранный день', async ({ page }) => {
  await page.goto('/?mock=1&cycle=1#/calendar');
  await page.getByRole('button', { name: /^8 ноября/ }).click();
  const mark = page.getByRole('button', { name: 'Отметить' });
  await mark.click();
  await expect(page.getByRole('button', { name: /^8 ноября.*начало месячных$/ })).toBeVisible();
  await page.getByRole('button', { name: 'Отмечено' }).click();
  await expect(page.getByRole('button', { name: 'Отметить' })).toBeVisible();
});

// Запись не теряется: закрыли запись без сохранения → главная предлагает дописать.
test('черновик: назад без сохранения, «Дописать»', async ({ page }) => {
  await page.goto('/?mock=1#/record');
  await page.getByRole('slider').first().fill('8');
  await page.waitForTimeout(600); // черновик пишется с задержкой
  await page.goto('/?mock=1#/');
  await expect(page.getByText('Запись не сохранена')).toBeVisible();
  await expect(page.getByText(/сила 8/)).toBeVisible();
  await page.getByRole('button', { name: 'Дописать' }).click();
  await expect(page.getByRole('slider').first()).toHaveValue('8');
});

test('удаление приступа с «Отменить»', async ({ page }) => {
  await page.goto('/?mock=1#/');
  const last = page.locator('.cell').first();
  const title = (await last.textContent())!;
  await last.click();
  await page.getByRole('button', { name: 'Удалить запись' }).click();
  await expect(page.getByText('Приступ удалён')).toBeVisible();
  await page.screenshot({ path: 'e2e/__screenshots__/undo-light.png', animations: 'disabled' });
  await page.getByRole('button', { name: 'Отменить' }).click();
  await expect(page.getByText('Приступ удалён')).toHaveCount(0);
  await expect(page.locator('.cell').first()).toHaveText(title);
});

test('пустой день отмечается «Не болело» и отметка снимается', async ({ page }) => {
  await page.goto('/?mock=1#/calendar');
  await page.getByRole('button', { name: '7 ноября, нет записи' }).click();
  await expect(page.getByText('Нет записей. Как было в этот день?')).toBeVisible();
  await page.waitForTimeout(300);
  await page.screenshot({ path: 'e2e/__screenshots__/calendar-empty-day-light.png', fullPage: true, animations: 'disabled' });
  await page.getByRole('button', { name: 'Не болело' }).click();
  await expect(page.getByText('7 ноября отмечено без боли')).toBeVisible();
  await expect(page.getByRole('button', { name: '7 ноября, без боли' })).toBeVisible();
  await page.getByRole('button', { name: 'Снять отметку' }).click();
  await expect(page.getByRole('button', { name: '7 ноября, нет записи' })).toBeVisible();
});

const seed = (page: Page, data: Record<string, unknown>) => page.addInitScript((items) => {
  // Только при первом открытии: перезагрузка внутри теста не должна вернуть исходные данные.
  if (sessionStorage.getItem('seeded')) return;
  sessionStorage.setItem('seeded', '1');
  for (const [k, v] of Object.entries(items)) localStorage.setItem(k, JSON.stringify(v));
}, data);

/** Новая запись: с шага силы на шаг лекарств. */
async function toMeds(page: Page) {
  await page.getByRole('button', { name: 'Дальше' }).click();
  await expect(page.getByRole('heading', { name: 'Где болит?' })).toBeVisible();
  await page.getByRole('button', { name: 'Дальше' }).click();
}

// Плоская схема — запасной вариант, если 3D не запустилось.
for (const theme of ['light', 'dark'] as const) {
  test(`record-flat ${theme}`, async ({ page }) => {
    await page.goto(`/?mock=1&theme=${theme}&flat=1#/record`);
    await page.getByRole('button', { name: 'Дальше' }).click();
    await page.getByRole('button', { name: 'Как в прошлый раз' }).click();
    await page.getByRole('button', { name: /Левый висок/ }).first().press('Enter');
    await page.screenshot({ path: `e2e/__screenshots__/record-flat-${theme}.png`, fullPage: true, animations: 'disabled' });
  });
}

test('3D отказало во время записи: включается плоская схема, отметки на месте', async ({ page }) => {
  await page.goto('/?mock=1#/record');
  await page.getByRole('button', { name: 'Дальше' }).click();
  await page.locator('.h3c canvas').waitFor();
  await page.getByRole('button', { name: 'Как в прошлый раз' }).click();
  await page.locator('.h3c canvas').evaluate((c: HTMLCanvasElement) => {
    (c.getContext('webgl2') ?? c.getContext('webgl'))!.getExtension('WEBGL_lose_context')!.loseContext();
  });
  await expect(page.locator('.head2d').first()).toBeVisible();
  await expect(page.locator('.zone.ep')).not.toHaveCount(0);
});

test('запись в три касания: сила, «Сохранить»', async ({ page }) => {
  await page.goto('/?mock=1#/');
  await page.getByRole('button', { name: 'Болит сейчас' }).click();
  await page.getByRole('slider').fill('7');
  await page.getByRole('radio', { name: 'Час назад' }).click();
  await page.getByRole('button', { name: 'Сохранить' }).click();
  await expect(page.locator('.live-now')).toHaveText('7');
  await expect(page.getByText('Приступ с 17:40')).toBeVisible();
});

test('шаги записи: «Назад» возвращает на шаг, время из будущего не сохраняется', async ({ page }) => {
  await page.goto('/?mock=1#/');
  await page.getByRole('button', { name: 'Болит сейчас' }).click();
  await page.getByRole('slider').fill('8');
  await page.getByRole('button', { name: 'Дальше' }).click();
  await page.getByRole('button', { name: '‹ Назад' }).click();
  await expect(page.getByRole('slider')).toHaveValue('8');
  await page.getByRole('radio', { name: 'Другое время' }).click();
  await page.getByLabel('Дата и время').fill('2026-11-29T20:00');
  await expect(page.getByRole('alert')).toHaveText('Это время ещё не наступило');
  await expect(page.getByRole('button', { name: 'Дальше' })).toBeDisabled();
  await expect(page.getByRole('button', { name: 'Сохранить' })).toBeDisabled();
});

test('незаконченная запись: «Начать новую» и «Дописать прежнюю»', async ({ page }) => {
  await seed(page, draftSeed);
  await page.goto('/?mock=1#/');
  await page.getByRole('button', { name: 'Болит сейчас' }).click();
  await page.getByRole('button', { name: 'Дописать прежнюю' }).click();
  await toMeds(page);
  // Черновик старого формата: лекарство на месте вместе со временем.
  await expect(page.getByLabel('Время приёма: Суматриптан')).toHaveValue('14:25');
  await page.goBack();
  await page.getByRole('button', { name: 'Болит сейчас' }).click();
  await page.getByRole('button', { name: 'Начать новую' }).click();
  await toMeds(page);
  await expect(page.getByLabel('Время приёма: Суматриптан')).toHaveCount(0);
  await page.goBack();
  await expect(page.getByText('Запись не сохранена')).toHaveCount(0);
});

test('«Добавить лекарство» из записи возвращает в ту же форму', async ({ page }) => {
  await page.goto('/?mock=1#/');
  await page.getByRole('button', { name: 'Болит сейчас' }).click();
  await page.getByRole('slider').first().fill('9');
  await toMeds(page);
  await page.getByRole('button', { name: 'Добавить лекарство' }).click();
  await page.getByLabel('Название').fill('Напроксен');
  await page.getByRole('button', { name: 'Сохранить' }).click();
  await page.getByRole('button', { name: 'Больше: Напроксен' }).click();
  await expect(page.getByLabel('Время приёма: Напроксен')).toBeVisible();
  await page.getByRole('button', { name: 'Сохранить', exact: true }).click();
  await expect(page.locator('.live-now')).toHaveText('9');
});

for (const theme of ['light', 'dark'] as const) {
  test(`два приёма и конец приступа ${theme}`, async ({ page }) => {
    await page.goto(`/?mock=1&theme=${theme}#/`);
    await page.getByRole('button', { name: 'Болит сейчас' }).click();
    await toMeds(page);
    await page.getByRole('button', { name: 'Больше: Ибупрофен' }).click();
    await page.getByRole('button', { name: 'Сохранить и дополнить' }).click();
    await page.getByRole('button', { name: 'Ещё приём: Ибупрофен' }).click();
    await page.getByLabel('Время приёма: Ибупрофен', { exact: true }).fill('10:05');
    await page.getByRole('button', { name: /Подробнее о боли/ }).click();
    await page.getByRole('radio', { name: '1–4 ч', exact: true }).click();
    await page.getByLabel('Когда началось').fill('2026-11-29T10:00');
    await page.getByLabel('Закончился').fill('2026-11-29T09:00');
    await expect(page.getByRole('alert')).toHaveText('Конец раньше начала');
    await expect(page.getByRole('button', { name: 'Сохранить' })).toBeDisabled();
    await page.getByLabel('Закончился').fill('2026-11-29T12:30');
    await expect(page.getByText('Длился 2 ч 30 мин')).toBeVisible();
    await page.screenshot({ path: `e2e/__screenshots__/record-end-${theme}.png`, fullPage: true, animations: 'disabled' });
    await page.getByRole('button', { name: 'Сохранить' }).click();
    // Сохранённый приступ открывается с теми же приёмами и концом.
    await page.locator('.cell').first().click();
    await expect(page.getByLabel('Время приёма: Ибупрофен', { exact: true })).toHaveValue('10:05');
    await expect(page.getByLabel('Время приёма: Ибупрофен, приём 2')).toBeVisible();
  });
}

test('отклонённую запись можно исправить', async ({ page }) => {
  await seed(page, rejectedSeed);
  await page.goto('/?mock=1#/');
  await page.getByRole('button', { name: 'Исправить' }).click();
  await expect(page.getByRole('alert')).toHaveText('Конец раньше начала');
  await page.getByLabel('Закончился').fill('');
  await page.getByRole('button', { name: 'Сохранить' }).click();
  await expect(page.getByRole('button', { name: 'Болит сейчас' })).toBeVisible();
  await expect(page.getByText('Запись не принята')).toHaveCount(0);
});

test('пустой дневник: «Сегодня не болело» начинает серию', async ({ page }) => {
  await page.goto('/?mock=1&empty=1#/');
  await page.getByRole('button', { name: 'Сегодня не болело' }).click();
  await expect(page.getByText('Без боли 1 день подряд')).toBeVisible();
});

test('тихий режим без приступа: «Прошло» ничего не записывает', async ({ page }) => {
  await page.goto('/?mock=1#/');
  const before = await page.locator('.cell').first().textContent();
  await page.goto('/?mock=1#/quiet');
  await page.getByRole('button', { name: 'Прошло' }).click();
  await expect(page.locator('.cell').first()).toHaveText(before!);
});

// Касание от 44 px, подписи от 13 px, нет горизонтальной прокрутки, конец экрана не закрыт нижней панелью.
for (const { name, path, query } of screens) {
  test(`размеры на 320 px: ${name}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 640 });
    await page.goto(`/?mock=1&${query ?? ''}#${path}`);
    await page.waitForLoadState('networkidle');
    await expect(page.locator('[aria-busy="true"]')).toHaveCount(0);
    const bad = await page.evaluate(() => {
      const out: string[] = [];
      const label = (el: Element) => `${el.tagName}.${el.className} «${(el.textContent || el.getAttribute('aria-label') || '').slice(0, 30)}»`;
      for (const el of document.querySelectorAll('button, a, input, select, textarea')) {
        const r = el.getBoundingClientRect();
        if (!r.width || getComputedStyle(el).visibility === 'hidden') continue;
        // Зона касания может быть больше видимой кнопки за счёт псевдоэлемента.
        const extra = ['::before', '::after'].map((p) => getComputedStyle(el, p))
          .filter((c) => c.content !== 'none' && c.position === 'absolute').map((c) => parseFloat(c.height) || 0);
        const h = Math.max(r.height, ...extra);
        if (h < 43.5) out.push(`${label(el)}: ${Math.round(h)} px`);
      }
      const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
      while (walk.nextNode()) {
        const el = walk.currentNode.parentElement!;
        if (!walk.currentNode.textContent!.trim() || !el.getBoundingClientRect().width || el.closest('svg, script, style')) continue;
        const size = parseFloat(getComputedStyle(el).fontSize);
        if (size < 13) out.push(`${label(el)}: шрифт ${size}`);
      }
      if (document.documentElement.scrollWidth > window.innerWidth) out.push(`ширина ${document.documentElement.scrollWidth}`);
      window.scrollTo(0, document.body.scrollHeight);
      const bar = document.querySelector('.tabs, .fake-main')?.getBoundingClientRect().top ?? window.innerHeight;
      const last = [...document.querySelectorAll('main > *:not(.toast)')].at(-1)?.getBoundingClientRect().bottom ?? 0;
      if (last > bar) out.push(`низ экрана закрыт: ${Math.round(last - bar)} px`);
      return out;
    });
    expect(bad).toEqual([]);
  });
}

test('выводы: касание месяца показывает его итоги', async ({ page }) => {
  await page.goto('/?mock=1#/insights');
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Без перемен: 10 дней с болью');
  await expect(page.getByText('25 из 29')).toBeVisible();
  await page.getByRole('button', { name: /^октябрь/ }).click();
  await expect(page.getByRole('button', { name: /^октябрь/ })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByText('31 из 31')).toBeVisible();
});

for (const theme of ['light', 'dark'] as const) {
  test(`онбординг спрашивает согласие и показывает полный текст ${theme}`, async ({ page }) => {
    await page.goto(`/?mock=1&theme=${theme}&onboarding=1#/onboarding`);
    await page.getByRole('button', { name: 'Дальше' }).click();
    await expect(page.getByRole('heading', { name: 'Где будут ваши записи' })).toBeVisible();
    await page.screenshot({ path: `e2e/__screenshots__/onboarding-consent-${theme}.png`, fullPage: true, animations: 'disabled' });
    await page.getByRole('button', { name: 'Полный текст' }).click();
    const policy = page.getByRole('dialog', { name: 'Согласие и политика' });
    await expect(policy.getByText('ссылка работает 7 дней', { exact: false })).toBeVisible();
    await page.screenshot({ path: `e2e/__screenshots__/policy-${theme}.png`, animations: 'disabled' });
    await policy.getByRole('button', { name: 'Понятно' }).click();
    await page.getByRole('button', { name: 'Согласиться и продолжить' }).click();
    await page.getByRole('button', { name: 'Дальше' }).click();
    await page.getByRole('button', { name: 'Начать' }).click();
    await expect(page.getByRole('button', { name: 'Болит сейчас' })).toBeVisible();
    await expect(page.getByText('Нужно ваше согласие')).toHaveCount(0);
  });
}

test('карточка согласия не показывается во время приступа', async ({ page }) => {
  await page.goto('/?mock=1&consent=1&active=1#/');
  await expect(page.getByRole('slider', { name: 'Сила боли сейчас' })).toBeVisible();
  await expect(page.getByText('Нужно ваше согласие')).toHaveCount(0);
});

test('карточка согласия пропадает после ответа', async ({ page }) => {
  await page.goto('/?mock=1&consent=1#/');
  await page.getByRole('button', { name: 'Согласиться' }).click();
  await expect(page.getByText('Нужно ваше согласие')).toHaveCount(0);
});

test('все данные выгружаются из настроек', async ({ page }) => {
  await page.goto('/?mock=1#/settings');
  await page.getByRole('button', { name: /Выгрузить все данные/ }).click();
  await expect(page.getByText('Данные отправлены в чат с ботом')).toBeVisible();
});

test('ссылка из чата открывает запись за нужный день', async ({ page }) => {
  await page.goto('/?mock=1&screen=day-2026-11-25#/');
  await expect(page).toHaveURL(/#\/record\?date=2026-11-25$/);
});
