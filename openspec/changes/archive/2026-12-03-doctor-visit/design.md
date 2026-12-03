# Design

## Context

Отчёт для врача сейчас — только PDF в чат (`POST /api/v1/reports/pdf`, `report.Build`).
Все `/api/*` закрыты `httpapi.Auth` (initData Telegram). Напоминания — таблица `reminders`:
регулярные по `local_time + days_mask + tz`, разовые (`med_followup`, `rest_check`) с
`local_time = NULL`, которые воркер выключает после срабатывания. Параллельно идут ветки A, B,
C, E; все меняют БД, поэтому только аддитивные изменения.

## Goals / Non-Goals

**Goals:** MIDAS с историей; дата приёма, вопросы и разовое напоминание за 3 дня; ссылка для
врача без входа на 7 дней с отзывом; MIDAS и вопросы в PDF.

**Non-Goals:** HIT-6; картинка календаря (задача 8, ветка F); «дни, когда боль мешала» в
подсказке MIDAS (поле появится в ветке A, подсказку можно расширить после её мерджа);
несколько приёмов сразу; доступ врача к редактированию.

## Decisions

### Схема БД (миграция `20261203190400_doctor_visit`)

```sql
midas_results  (id, user_id → users CASCADE, answers smallint[5] CHECK 0..92, score smallint,
                taken_at timestamptz, tz, local_date, created_at)
doctor_visits  (user_id PK → users CASCADE, visit_at timestamptz, tz, created_at, updated_at)
visit_questions(id, user_id → users CASCADE, text CHECK 1..300, done bool, created_at)
doctor_links   (id, user_id → users CASCADE, token_hash bytea UNIQUE, period text,
                created_at, expires_at, revoked_at)
reminders.kind += 'visit_prep'; local_time может быть NULL и у visit_prep
```

`score` хранится, а не считается в SQL: формула в одном месте (`diary.MIDASScore`), история
не поменяется, если формулу когда-нибудь уточнят. Down-миграция удаляет таблицы и строки
`visit_prep`, возвращает прежние CHECK.

### MIDAS — чистые функции в `diary`

`MIDASScore(answers) (int, error)` — проверка 5 ответов 0..92 и сумма;
`MIDASDue(last *time.Time, today) bool` — нет результата или прошло ≥ 90 дней. Таблицы тестов.
Подсказка «дней с болью за 3 месяца» — тот же расчёт, что в статистике (`diary.Days` по
`PainDays` + `DayLogs`), окно `PeriodWindow(today, "3m")`.

### Напоминание перед приёмом

Разовое напоминание `visit_prep` (как `rest_check`): `local_time = NULL`, воркер после отправки
выключает его сам. Момент считает чистая функция `reminders.VisitPrepAt(visitAt, loc, now)`:
дата приёма в зоне приёма минус 3 календарных дня, то же время «на часах» через
`resolveWallClock` (корректно для переходов на летнее время); `ok = false`, если момент уже
прошёл. При сохранении даты в одной транзакции: upsert `doctor_visits`, выключение старых
`visit_prep` пользователя, создание нового, если `ok`. Удаление даты — delete + выключение.
Бот при отправке перечитывает `doctor_visits`: если приёма нет или он сдвинулся — `errSkip`.

### Ссылка для врача

- Токен: `HMAC-SHA256(ключ, соль)`, base64url без паддинга (43 символа), где соль — 32 байта
  `crypto/rand`, а ключ выводится из токена бота (отдельный секрет не нужен). В БД — соль и
  `sha256(token)`: по хэшу ищем ссылку, по соли пользователь снова видит свою ссылку на экране,
  а утечка одной базы не даёт открыть ни одну ссылку.
- Создание в транзакции: `revoked_at = now()` у действующих ссылок пользователя, insert новой
  с `expires_at = now + 7 дней`. Отзыв — `revoked_at = now()`.
- Публичная страница `GET /d/{token}` — вне `/api`, поэтому правило «любой `/api/*` за Auth»
  не нарушается. Отдельный chi-маршрут без Auth: валидирует формат токена, ищет
  `WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > now()`, иначе 404 с
  одинаковой страницей «Ссылка недействительна». Заголовки: `Cache-Control: no-store`,
  `X-Robots-Tag: noindex, nofollow`, `Referrer-Policy: no-referrer`, CSP `default-src 'none';
  style-src 'unsafe-inline'`. `GET /d/{token}/pdf` отдаёт тот же PDF для скачивания.
- Страница — серверный HTML (`html/template`, без JS): врачу не нужен Telegram SDK. Данные
  страницы и PDF собираются одной функцией `reportData` (выносится из `buildReport`), поэтому
  содержание совпадает (DRY). Отчёт считается на момент открытия за 3 месяца.
- Caddy: `/d/*` добавляется в `@backend`; Vite proxy — тоже. URL ссылки строится из
  `WEBAPP_URL` (тот же домен); если он не задан — из заголовков запроса не строим, API
  возвращает только путь, фронт добавляет `location.origin`.

### API (все новые, за Auth)

```
GET    /api/v1/midas            → {results: [...], due, hint: {pain_days, from, to}}
POST   /api/v1/midas            {answers: [5]int} → result
GET    /api/v1/visit            → {visit: {visit_at, tz} | null, reminder_at | null, questions: [...]}
PUT    /api/v1/visit            {visit_at} → то же
DELETE /api/v1/visit            → то же (дата удалена)
POST   /api/v1/visit/questions  {text} → question
PATCH  /api/v1/visit/questions/{id} {done}
DELETE /api/v1/visit/questions?done=true  (убрать отмеченные) и /{id}
GET    /api/v1/doctor-link      → {link: {url, expires_at} | null}
POST   /api/v1/doctor-link      → {link}
DELETE /api/v1/doctor-link      → 204
```

Хендлеры тонкие: разбор JSON, вызов чистых функций и запросов sqlc, транзакции через `inTx`.

### Webapp

`screens/Visit.tsx` (дата `datetime-local`, вопросы, MIDAS-карточка, отправка) и
`screens/Midas.tsx` (вопрос, степпер, прошлый результат, MainButton «Дальше»/«Сохранить»).
Логика отправки PDF с запросом прав выносится из `Dynamics` в общий хук `useSendReport`, чтобы
не дублировать. Моки в `mock/server.ts`, тексты в `i18n/ru.ts`, скриншоты `visit`, `midas`.

## Risks / Trade-offs

- **Номер миграции** может столкнуться с ветками A/B/C/E → перенумеровать при мердже (правило
  плана).
- **Ссылка без входа** раскрывает медданные любому, у кого она есть → короткий срок, одна
  активная ссылка, мгновенный отзыв, 256-битный токен, только хэш в БД, noindex/no-referrer.
- **Нет лимита запросов к `/d/`**: перебор 256-битного токена бессмыслен; построение отчёта
  дорогое, но доступно только по действующей ссылке.
