# AGENTS.md

Правила проекта для людей и ИИ-агентов (Claude Code, Codex и др.). `CLAUDE.md` подключает этот файл.

«Мигрёнок» — дневник головной боли: Telegram Mini App + бот @migryonok_bot. Монорепо.
Общение, комментарии в коде, спеки и коммиты — по-русски; идентификаторы — по-английски.

## Стек

- `backend/` — Go 1.27: chi (HTTP), go-telegram/bot, PostgreSQL через pgx/v5 + sqlc, миграции goose
  (встроены в бинарник, применяются при старте). Один процесс: API + бот + планировщик.
- `webapp/` — React 19 + TypeScript + Vite + `@tma.js/sdk-react` (бывший `@telegram-apps/sdk-react`),
  react-router, TanStack Query, three.js + @react-three/fiber (3D-голова), Luxon.
  Без UI-кита: свои компоненты на токенах `src/design/tokens.ts`. Тексты — `src/i18n/ru.ts`.
- `openspec/` — требования (OpenSpec, схема spec-driven).
- `deploy/` — прод: docker compose + Caddy + DuckDNS на VPS, образы в GHCR. Релиз — тег `v*`,
  workflow `.github/workflows/release.yml` (CI → образы → GitHub Release → деплой по SSH).

## Команды

```sh
make db-up              # Postgres в Docker (локально через Colima)
make backend            # API :8080 + бот (long polling) + планировщик
make webapp             # Vite :5173, /api проксируется на :8080
make lint               # go vet + golangci-lint (backend) + oxlint (webapp)
make lint-fix           # автоисправления линтеров и форматирование
make test               # lint + go test + vitest + сборка webapp
make e2e                # скриншоты экранов (Playwright, ?mock=1)
make test-integration   # тесты с реальной БД (TEST_DATABASE_URL)
make sqlc               # после правки SQL в backend/internal/storage/queries
make api-types          # после правки ответов или тел запросов API
make specs              # openspec validate --all --strict
```

## Правила кода

- **Сначала спека.** Новое поведение — через изменение OpenSpec (`/openspec-propose`), затем
  реализация (`/openspec-apply-change`) и архив. Текущие требования — `openspec/specs/*/spec.md`.
- **Время.** Сервер и БД в UTC, все моменты — `timestamptz`. У событий храним `tz` (IANA) и
  `local_date` на момент записи; календарь и «дни с болью» считаются по `local_date`.
  Напоминания: источник правды `local_time + days_mask + tz`, `next_fire_at` — кэш, считается
  только через `reminders.NextFireAt`. Никаких фиксированных смещений вроде «+3».
- **Авторизация.** Любой `/api/*` за middleware `httpapi.Auth`: `Authorization: tma <initDataRaw>`.
  User id берём только из проверенной initData. Таймзона устройства — заголовок `X-Timezone`.
- **SQL.** Запросы пишем в `backend/internal/storage/queries/*.sql`, код генерирует sqlc в
  `internal/storage/db` (не править руками). Схема меняется только новой миграцией goose.
  Имя миграции — с временной меткой UTC: `YYYYMMDDHHMMSS_<что>.sql` (так делает `goose create`),
  не следующий номер: параллельные ветки не конфликтуют. Старые `00001`–`00005` не переименовывать.
- **Контракт API.** `webapp/src/api/schema.gen.ts` создаётся из структур сервера (`make api-types`), а
  `contract.ts` сверяет с ним типы приложения при сборке. Новый ответ или тело — добавить в `apiTypes`
  (`schema_test.go`) и в `contract.ts`.
- **Тесты.** Логика времени и подписи покрыта табличными тестами — расширять их при изменениях.
  Тесты с БД пропускаются без `TEST_DATABASE_URL`.
- **Без сети.** Действия дневника вызываются через `src/api/diary.ts`, не через `api`: без связи они ждут в
  очереди (`lib/outbox.ts`) и сразу видны на экране (`lib/pending.ts`). Новое действие — новый вид `Op`.
- **Журнал и оповещения.** Сообщение уровня `Error` уходит владельцу в Telegram: в тексте только название сбоя,
  данные — в атрибутах.
- **Фронт.** Цвета из темы Telegram (`--tg-theme-*`) и токенов (`--mg-*`), хардкод цветов в
  компонентах ловит тест. Нативные MainButton/BackButton/HapticFeedback, без анимаций в тихом
  режиме и при `prefers-reduced-motion`. Новый экран — с моковыми данными в `src/mock` и
  скриншотом в `e2e/screens.spec.ts`. Макеты — `docs/design/mockups.html`.
- **Продукт.** Запись приступа — 3 тапа; все детали необязательны. Никаких диагнозов и советов по
  препаратам. Не больше одного напоминания в день по умолчанию, без маркетинговых сообщений.
- Секреты только в `.env` (в git не попадает), пример — `.env.example`.

## Линтеры

Перед коммитом `make lint` должен проходить без замечаний; CI запускает то же самое.

- **Backend** — golangci-lint v2 (версия зафиксирована в `Makefile` и CI), конфиг
  `backend/.golangci.yml`. Включены: `govet` (все проверки, кроме `fieldalignment` и `shadow`),
  `staticcheck`, `errcheck`, `unused`, `ineffassign`, `gocritic` (diagnostic/style/performance),
  `wsl_v5` (пустые строки вокруг блоков и `return`), `whitespace`, `revive`, `errorlint`, `gosec`,
  `bodyclose`, `noctx`, `contextcheck`, `sqlclosecheck`, `rowserrcheck`, `exhaustive`, `unparam`,
  `modernize`, `perfsprint`, `usestdlibvars`, `unconvert`, `misspell`, `nolintlint`;
  форматтеры `gofmt` и `goimports`.
- **Webapp** — oxlint (`npm run lint`), типы проверяет `tsc -b` при сборке.
- Большинство замечаний (включая `wsl_v5` и форматирование) чинит `make lint-fix`.
- `//nolint` — только с конкретным линтером и причиной: `//nolint:errcheck // причина`.
  Отключать проверку в конфиге — осознанно и с комментарием, почему.

## Ветки и коммиты

- `master` — только через PR. Одна ветка — одна задача (обычно одно изменение OpenSpec).
  Имя ветки: `<type>/<кратко-через-дефис>`, например `feat/attack-logging`, `fix/reminder-dst`.
- Коммиты — [Conventional Commits](https://www.conventionalcommits.org/ru/v1.0.0/):

  ```
  <type>(<scope>): <что сделано>

  <зачем и что важно знать — по необходимости>
  ```

  Описание — по-русски, со строчной буквы, без точки в конце, до ~72 символов,
  в повелительном наклонении: `feat(bot): добавить вечерний чек-ин`.

- **type:**

  | type | когда |
  |---|---|
  | `feat` | новое поведение для пользователя |
  | `fix` | исправление ошибки |
  | `refactor` | изменение кода без изменения поведения |
  | `perf` | производительность |
  | `test` | только тесты |
  | `docs` | документация, README, AGENTS.md |
  | `style` | форматирование без изменения логики |
  | `build` | сборка, зависимости, версия Go/Node |
  | `ci` | GitHub Actions |
  | `chore` | прочее обслуживание (конфиги линтеров, .gitignore) |

- **scope** — часть системы; если затронуто несколько, берём главную или опускаем scope:

  | scope | что |
  |---|---|
  | `api` | `backend/internal/httpapi` — HTTP API |
  | `auth` | проверка initData (`internal/telegram/initdata`, `httpapi.Auth`) |
  | `bot` | `backend/internal/bot` — Telegram-бот |
  | `reminders` | `backend/internal/reminders` — расписание и отправка напоминаний |
  | `db` | миграции, SQL-запросы, sqlc (`internal/storage`) |
  | `config` | `backend/internal/config`, `.env.example` |
  | `backend` | бэкенд целиком или `cmd/` |
  | `webapp` | Mini App |
  | `specs` | `openspec/` |
  | `infra` | `Makefile`, `docker-compose.yml`, `deploy/`, Dockerfile, окружение разработки |
  | `ci` | `.github/workflows` (обычно с типом `ci`) |
  | `deps` | обновление зависимостей (обычно с типом `build`) |

- Ломающее изменение (API, схема БД без обратной совместимости) — `!` после scope и блок
  `BREAKING CHANGE:` в теле: `feat(api)!: перейти на /api/v2`.
- Коммиты агентов заканчиваются строкой `Co-Authored-By: …`.

Примеры:

```
feat(webapp): добавить экран записи приступа в 3 тапа
fix(reminders): не сдвигать напоминание при переходе на летнее время
build(backend): перейти на Go 1.27.4
chore(backend): настроить golangci-lint
docs: описать правила коммитов в AGENTS.md
```

## Источники

- Исследование ниши и список фич: https://claude.ai/artifact/KKbm8cwMycEaV1DHVtX1cE
- Макеты UI/UX: https://claude.ai/artifact/66Qhaqc5Ux35uxa7Na382L
- Telegram Mini Apps: https://core.telegram.org/bots/webapps
- SDK: https://docs.telegram-mini-apps.com
