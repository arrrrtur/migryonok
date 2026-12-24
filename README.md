# Мигрёнок

Дневник головной боли внутри Telegram: Mini App + бот [@migryonok_bot](https://t.me/migryonok_bot).

Приступ записывается за 3 тапа, вечером бот сам спрашивает «Как голова сегодня?», а календарь и
выводы показывают то, что нужно врачу: дни с болью, дни с таблетками, среднюю интенсивность,
эффект лечения.

> Мигрёнок не медицинское изделие, не ставит диагнозов и не советует препараты.

## Что умеет MVP

- Быстрая запись приступа: шкала 0–10, длительность, локализация, симптомы.
- Триггеры: системный набор и свои, частые первыми.
- Аптечка, приём в 1 тап, вопрос «помогло?» через 2 часа, счётчик дней с обезболивающими.
- Напоминания в выбранное локальное время с учётом часового пояса и перехода на летнее время.
- Календарь-тепловая карта и выводы по месяцам.

Требования описаны в [`openspec/specs`](openspec/specs), исследование ниши и макеты — по ссылкам в
[AGENTS.md](AGENTS.md#источники).

## Стек

| Часть | Технологии |
| --- | --- |
| Backend, бот, планировщик | Go, [chi](https://github.com/go-chi/chi), [go-telegram/bot](https://github.com/go-telegram/bot), PostgreSQL, [pgx](https://github.com/jackc/pgx), [sqlc](https://sqlc.dev), [goose](https://github.com/pressly/goose) |
| Mini App | React 19, TypeScript, [Vite](https://vite.dev), [@tma.js/sdk-react](https://docs.telegram-mini-apps.com), react-router, TanStack Query, three.js + @react-three/fiber, Luxon |
| Требования | [OpenSpec](https://github.com/Fission-AI/OpenSpec) |

## Структура

```
backend/            Go: REST API, бот и планировщик напоминаний в одном бинарнике
  cmd/migryonok/    точка входа
  internal/
    httpapi/        роутер chi, проверка initData, хендлеры
    bot/            бот: /start, чек-ин, отправка напоминаний
    reminders/      расчёт next_fire_at с таймзонами и DST, воркер
    diary/          подсчёты дневника: серии, дни с болью и таблетками, статистика
    report/         отчёт врачу: PDF, страница по ссылке, таблицы CSV
    telegram/       проверка подписи initData
    storage/        миграции, SQL-запросы, сгенерированный sqlc-код
webapp/             Telegram Mini App (React + Vite)
  src/design/       дизайн-токены из макета (tokens.ts → tokens.css)
  src/mock/         моковый API для ?mock=1 (данные макета)
  e2e/              Playwright: скриншоты экранов в светлой и тёмной теме
docs/design/        копия кликабельных макетов
openspec/           спецификации и изменения (spec-driven разработка)
deploy/             прод: docker compose, Caddyfile, скрипт деплоя
```

## Запуск на локалке для тестов

Нужны Go 1.27.4+, Node 22+, Docker (на macOS — через [Colima](https://github.com/abiosoft/colima):
`colima start`) и `cloudflared` для туннеля (`brew install cloudflared`).

Схема: Telegram открывает Mini App по HTTPS-адресу туннеля → туннель ведёт на Vite (`:5173`) →
Vite проксирует `/api` на backend (`:8080`). Поэтому туннель нужен один, на порт 5173.
Бот работает через long polling, webhook и публичный адрес для backend не нужны.

### 1. Бот и `.env`

1. В [@BotFather](https://t.me/BotFather): `/newbot` → скопируйте токен. Для тестов лучше
   отдельный бот, не боевой: один токен может слушать только один запущенный backend.
2. Создайте `.env` из примера и впишите токен:
   ```sh
   cp .env.example .env
   # BOT_TOKEN=123456:ABC...
   # WEBAPP_URL оставьте пустым — заполним после туннеля
   ```

### 2. База

```sh
make db-up        # Postgres 17 в Docker, ждёт healthcheck
```

Миграции применяются сами при старте backend. Остановить базу — `make db-down`
(данные остаются в volume `pgdata`).

### 3. Backend

```sh
make backend      # API :8080 + бот (long polling) + планировщик напоминаний
```

В логе должны быть `http listening` и отсутствие ошибок бота. Проверка: `curl localhost:8080/healthz`
отвечает `204`.

### 4. Mini App

В другом терминале:

```sh
make webapp       # Vite на http://localhost:5173, /api проксируется на :8080
```

### 5. Туннель

В третьем терминале:

```sh
cloudflared tunnel --url http://localhost:5173
```

В выводе будет адрес вида `https://some-words.trycloudflare.com` — это и есть адрес Mini App.
Домены `*.trycloudflare.com` и `*.ngrok-free.app` уже разрешены в `webapp/vite.config.ts`
(`allowedHosts`); для другого туннеля добавьте его домен туда же. Вместо cloudflared подойдёт
`ngrok http 5173`.

### 6. Подключить адрес к боту

1. Впишите адрес туннеля в `.env`: `WEBAPP_URL=https://some-words.trycloudflare.com`.
2. Перезапустите backend (`Ctrl+C`, `make backend`). При старте бот сам ставит кнопку меню
   «Дневник» с этим адресом и команды `/start`, `/delete` — в @BotFather ничего настраивать не нужно.
3. В Telegram откройте бота → `/start` → «Открыть дневник» (или кнопка меню «Дневник»).

Адрес quick-туннеля cloudflared меняется при каждом перезапуске: тогда повторите шаг 6.
Если Telegram показывает старую версию, закройте Mini App и откройте заново.

### Отладка

- Инспектор WebView: Telegram Desktop → `Settings → Advanced → Experimental → Enable webview
  inspecting`, затем правый клик внутри Mini App → Inspect. Для мобильных —
  [тестовое окружение](https://docs.telegram-mini-apps.com/platform/test-environment).
- **401 на запросы** — приложение открыто не из Telegram (в браузере подпись initData фейковая)
  или initData старше 24 часов (`INITDATA_TTL`): переоткройте Mini App.
- **«Blocked request. This host is not allowed»** — домен туннеля не в `allowedHosts`.
- **Бот молчит / `409 Conflict` в логе** — этот токен уже слушает другой запущенный backend.
- **Напоминания:** планировщик проверяет очередь раз в минуту. Чтобы быстро проверить, поставьте
  в «Уведомлениях» время на 2–3 минуты вперёд. «Помогло?» приходит через 2 часа после приёма,
  «Прошёл час. Как вы?» — через час после «Лягу полежать».
- Начать с чистого листа — `/delete` в боте или кнопка «Удалить все мои данные» в настройках.
- Если `go` или `npm` ходят в корпоративный реестр (`GOPROXY`, `~/.npmrc`), для этого проекта
  можно переопределить:
  ```sh
  export GOPROXY=https://proxy.golang.org,direct GOSUMDB=sum.golang.org GOTOOLCHAIN=go1.27.4+auto
  (cd webapp && npm ci --registry=https://registry.npmjs.org/)
  ```

### Без Telegram и без backend

`make webapp` и откройте http://localhost:5173/?mock=1 — приложение работает на данных макета
(ноябрь 2026, «сегодня» 29 ноября), нативные MainButton и BackButton рисуются на странице.

- `&theme=dark` — тёмная тема Telegram, `&active=1` — идущий приступ, `&empty=1` — пустой
  дневник, `&onboarding=1` — онбординг, `&fail=1` — экран ошибки, `&flat=1` — плоская схема
  зон вместо 3D;
- экран сразу: `#/record`, `#/quiet`, `#/calendar`, `#/insights`, `#/kit`, `#/notifications`.

### Тесты

```sh
make lint               # golangci-lint + oxlint
make test               # lint + go test + vitest + сборка webapp
make test-integration   # go test с реальной БД из .env (нужен make db-up)
make specs              # openspec validate --all --strict
```

Остальные команды: `make help`.

### Скриншоты экранов

`make e2e` собирает приложение и сохраняет скриншоты всех экранов на моковых данных (390 px,
светлая и тёмная тема) в `webapp/e2e/__screenshots__`. Нужен браузер: `npx playwright install
chromium` или уже установленный Google Chrome — `PW_CHANNEL=chrome make e2e`.

### Что проверить в Telegram

1. `/start` у бота → «Открыть дневник» или кнопка меню «Дневник».
2. Онбординг: лекарства, время вопроса, часовой пояс.
3. «Болит сейчас» → шкала → «Сохранить запись»; 3D-голова, «Свет раздражает» → тихий режим.
4. Тихий режим: «Принял …» (через 2 ч бот спросит «Помогло?»), «Лягу полежать» (через час
   «Прошёл час. Как вы?»), «Прошло».
5. Календарь, выводы, вкладка «Врачу»: PDF и таблицы приходят в чат.
6. Уведомления: поставьте время на ближайшие минуты — придёт «Как голова сегодня?».
7. «🤕 Болит» в чате → сила → лекарство: сообщение становится карточкой, «Легче» и «Прошло» меняют её на
   месте. `/today` открывает карточку или вопрос о дне.
8. `/delete` удаляет все данные.

## Деплой и релизы

Прод — VPS с `docker compose` (Postgres, backend, Caddy с HTTPS) и бесплатным доменом DuckDNS.
Версия выходит тегом: `git tag v0.1.0 && git push origin v0.1.0` → GitHub Actions собирает образы
в GHCR, публикует GitHub Release с changelog и деплоит на сервер. Настройка сервера, секреты и откат —
в [deploy/README.md](deploy/README.md).

## Правила

Код, линтеры, ветки и формат коммитов (Conventional Commits) описаны в [AGENTS.md](AGENTS.md).
Перед коммитом: `make lint` (автоисправления — `make lint-fix`).

## Разработка через OpenSpec

Новая фича начинается с изменения в `openspec/changes/`, а не с кода:
предложение → дельта спеки → дизайн → задачи → реализация → архив.
В Claude Code для этого есть скиллы `/openspec-propose`, `/openspec-apply-change`,
`/openspec-archive-change` (лежат в `.claude/skills`). Проверка спек: `make specs`.

## Лицензия

Код распространяется по лицензии [MIT](LICENSE).

Название «Мигрёнок», логотип и персонаж-маскот не входят в MIT-лицензию: использовать их
в своих продуктах и форках без разрешения автора нельзя. Форки должны выбрать другое название
и оформление.
