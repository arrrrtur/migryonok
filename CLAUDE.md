# CLAUDE.md

«Мигрёнок» — дневник головной боли: Telegram Mini App + бот @migryonok_bot. Монорепо.
Общение, комментарии в коде, спеки и коммиты — по-русски; идентификаторы — по-английски.

## Стек

- `backend/` — Go 1.27: chi (HTTP), go-telegram/bot, PostgreSQL через pgx/v5 + sqlc, миграции goose
  (встроены в бинарник, применяются при старте). Один процесс: API + бот + планировщик.
- `webapp/` — React 19 + TypeScript + Vite + `@telegram-apps/sdk-react`. Позже Three.js для 3D-головы.
- `openspec/` — требования (OpenSpec, схема spec-driven).

## Команды

```sh
make db-up              # Postgres в Docker
make backend            # API :8080 + бот (long polling) + планировщик
make webapp             # Vite :5173, /api проксируется на :8080
make test               # go vet + go test + lint и сборка webapp
make test-integration   # тесты с реальной БД (TEST_DATABASE_URL)
make sqlc               # после правки SQL в backend/internal/storage/queries
make specs              # openspec validate --all --strict
```

## Правила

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
- **Тесты.** Логика времени и подписи покрыта табличными тестами — расширять их при изменениях.
  Тесты с БД пропускаются без `TEST_DATABASE_URL`.
- **Фронт.** Цвета из темы Telegram (`--tg-theme-*`), нативные MainButton/BackButton/HapticFeedback,
  без анимаций в режиме «во время приступа» и при `prefers-reduced-motion`.
- **Продукт.** Запись приступа — 3 тапа; все детали необязательны. Никаких диагнозов и советов по
  препаратам. Не больше одного напоминания в день по умолчанию, без маркетинговых сообщений.
- Секреты только в `.env` (в git не попадает), пример — `.env.example`.

## Источники

- Исследование ниши и список фич: https://claude.ai/artifact/KKbm8cwMycEaV1DHVtX1cE
- Макеты UI/UX: https://claude.ai/artifact/66Qhaqc5Ux35uxa7Na382L
- Telegram Mini Apps: https://core.telegram.org/bots/webapps
- SDK: https://docs.telegram-mini-apps.com
