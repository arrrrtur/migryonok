// Работа без сети: приложение без ?mock=1, ответы сервера подставляет тест. «Нет сети» — запросы к
// API обрываются.
import { expect, test, type Page } from '@playwright/test';

interface Call {
  method: string;
  path: string;
  body: Record<string, unknown> | null;
}

const NOW = new Date('2026-12-04T12:00:00Z');
const med = {
  id: 1, name: 'Суматриптан', dose: '50 мг', kind: 'triptan', monthly_limit_days: 10, archived: false, days_this_month: 0,
  last_taken_at: null, reminder: null,
};

// Вне Telegram SDK после перезагрузки вкладки не разбирает свои же сохранённые параметры запуска.
// В Telegram каждый запуск приходит со своими.
test.beforeEach(({ page }) => page.addInitScript(() => sessionStorage.clear()));

/** Сервер с одним пользователем: помнит созданный приступ. */
async function server(page: Page) {
  const s = { online: true, calls: [] as Call[], attack: null as Record<string, unknown> | null };
  const today = () => ({
    streak: 2, best_streak_month: 2, pill_days: { count: 0, limit: 10 }, pressure: null, last_attack: s.attack, active_attack: s.attack,
    week: ['11-30', '12-01', '12-02', '12-03', '12-04', '12-05', '12-06']
      .map((d) => ({ date: `2026-${d}`, max_intensity: null, had_pain: false })),
  });
  const answers: Record<string, () => unknown> = {
    'GET /me': () => ({
      id: 1, first_name: 'Аня', tz: 'Europe/Moscow', onboarded: true, tz_mismatch: false, write_access: true, track_cycle: false, consent_needed: false,
    }),
    'GET /medications': () => [med],
    'GET /triggers': () => [],
    'GET /today': today,
    'POST /attacks': () => {
      const b = s.calls.at(-1)!.body!;
      s.attack = {
        id: 42, started_at: b.started_at, ended_at: null, end_unknown: false, last_date: null, local_date: '2026-12-04',
        tz: 'Europe/Moscow', duration_bucket: 'ongoing', intensity: b.intensity, readings: [{ at: b.started_at, intensity: b.intensity }],
        seen_at: b.started_at, zones: [], side_pattern: null, radiates: [], character: [], symptoms: [], impact: null, aura_types: [],
        aura_duration: null, aura_timing: null, trigger_ids: [], note: '', quiet_mode_used: false, intakes: [],
      };
      return s.attack;
    },
    'POST /attacks/42/readings': () => {
      const b = s.calls.at(-1)!.body!;
      s.attack = { ...s.attack, intensity: b.intensity, readings: [...(s.attack!.readings as unknown[]), { at: b.at, intensity: b.intensity }] };
      return s.attack;
    },
    'POST /attacks/42/intakes': () => {
      const b = s.calls.at(-1)!.body!;
      const i = { id: 7, attack_id: 42, medication_id: 1, medication_name: med.name, dose: med.dose, qty: 1, taken_at: b.taken_at, relief: null };
      s.attack = { ...s.attack, intakes: [i] };
      return i;
    },
  };
  await page.route('**/api/v1/**', async (route) => {
    if (!s.online) return route.abort('internetdisconnected');
    const r = route.request();
    const path = new URL(r.url()).pathname.replace('/api/v1', '');
    s.calls.push({ method: r.method(), path, body: r.postDataJSON() });
    const f = answers[`${r.method()} ${path}`];
    return f ? route.fulfill({ json: f() }) : route.fulfill({ status: 404, json: { error: 'not found' } });
  });
  await page.clock.install({ time: NOW });
  return s;
}

test('приступ без сети: запись, замер и таблетка уходят по порядку, когда связь вернулась', async ({ page }) => {
  const s = await server(page);
  await page.goto('/#/');
  await expect(page.getByRole('button', { name: 'Болит сейчас' })).toBeVisible();
  await page.clock.runFor(1000);

  // Перезапуск без сети: главная из сохранённых данных.
  s.online = false;
  await page.reload();
  await page.getByRole('button', { name: 'Болит сейчас' }).click();
  await page.getByRole('button', { name: 'Сохранить' }).first().click();
  await expect(page.getByText('Как сейчас?')).toBeVisible();
  await expect(page.getByText('Нет связи', { exact: true })).toBeVisible();

  await page.clock.fastForward('20:00');
  await page.getByRole('slider').first().press('ArrowRight');
  await page.getByRole('button', { name: /^Записать/ }).click();
  await page.getByRole('button', { name: 'Принял таблетку' }).click();
  await page.getByRole('button', { name: /Суматриптан/ }).click();
  await expect(page.locator('.taken', { hasText: 'Суматриптан 50 мг в 15:20' })).toBeVisible();
  await expect(page.getByText(/3 отметки сохранены/)).toBeVisible();
  await page.screenshot({ path: 'e2e/__screenshots__/offline-live.png', fullPage: true, animations: 'disabled' });
  await page.getByRole('button', { name: 'Дополнить запись' }).click();
  await expect(page.getByRole('button', { name: 'Отметить на голове' })).toBeVisible();
  await page.goBack();

  s.online = true;
  s.calls = [];
  await page.evaluate(() => window.dispatchEvent(new Event('online')));
  await expect(page.getByText('Нет связи', { exact: true })).toHaveCount(0);
  const writes = s.calls.filter((c) => c.method !== 'GET');
  expect(writes.map((c) => c.path)).toEqual(['/attacks', '/attacks/42/readings', '/attacks/42/intakes']);
  // Время — когда это было, а не когда появилась связь.
  expect(String(writes[1].body!.at)).toContain('12:20');
  await expect(page.locator('.taken', { hasText: 'Суматриптан 50 мг в 15:20' })).toHaveCount(1);
});

test('сервер не отвечает: видно, что данные сохранённые', async ({ page }) => {
  const s = await server(page);
  await page.goto('/#/');
  await expect(page.getByRole('button', { name: 'Болит сейчас' })).toBeVisible();
  await page.clock.runFor(1000);
  s.online = false;
  await page.clock.fastForward('10:00');
  await page.reload();
  await page.clock.runFor(3000);
  await expect(page.getByText('Нет связи. Данные на 15:00')).toBeVisible();
  await page.screenshot({ path: 'e2e/__screenshots__/offline-today.png', fullPage: true, animations: 'disabled' });
  s.online = true;
  await page.getByRole('button', { name: 'Обновить' }).click();
  await expect(page.getByText(/Нет связи/)).toHaveCount(0);
});

test('файлы приложения на устройстве: страница открывается без сервера', async ({ page, context }) => {
  await page.goto('/?mock=1#/');
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => {}));
  await page.goto('/?mock=1&theme=dark#/');
  await expect(page.getByRole('button', { name: 'Болит сейчас' })).toBeVisible();
  await context.setOffline(true);
  await page.goto('/?mock=1&theme=light#/');
  await expect(page.getByRole('button', { name: 'Болит сейчас' })).toBeVisible();
});
