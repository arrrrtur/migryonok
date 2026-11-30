# Мигрёнок

Дневник головной боли внутри Telegram: Mini App + бот [@migryonok_bot](https://t.me/migryonok_bot).

Приступ записывается за 3 тапа, вечером бот сам спрашивает «Как голова сегодня?», а календарь и
динамика показывают то, что нужно врачу: дни с болью, дни с таблетками, среднюю интенсивность,
эффект лечения.

> Мигрёнок не медицинское изделие, не ставит диагнозов и не советует препараты.

## Что умеет MVP

- Быстрая запись приступа: шкала 0–10, длительность, локализация, симптомы.
- Триггеры: системный набор и свои, частые первыми.
- Аптечка, приём в 1 тап, вопрос «помогло?» через 2 часа, счётчик дней с обезболивающими.
- Напоминания в выбранное локальное время с учётом часового пояса и перехода на летнее время.
- Календарь-тепловая карта и месячная динамика.

Требования описаны в [`openspec/specs`](openspec/specs), исследование ниши и макеты — по ссылкам в
[AGENTS.md](AGENTS.md#источники).

## Стек

| Часть | Технологии |
| --- | --- |
| Backend, бот, планировщик | Go, [chi](https://github.com/go-chi/chi), [go-telegram/bot](https://github.com/go-telegram/bot), PostgreSQL, [pgx](https://github.com/jackc/pgx), [sqlc](https://sqlc.dev), [goose](https://github.com/pressly/goose) |
| Mini App | React, TypeScript, [Vite](https://vite.dev), [@telegram-apps/sdk-react](https://docs.telegram-mini-apps.com) |
| Требования | [OpenSpec](https://github.com/Fission-AI/OpenSpec) |

## Структура

```
backend/            Go: REST API, бот и планировщик напоминаний в одном бинарнике
  cmd/migryonok/    точка входа
  internal/
    httpapi/        роутер chi, проверка initData, хендлеры
    bot/            бот: /start, чек-ин, отправка напоминаний
    reminders/      расчёт next_fire_at с таймзонами и DST, воркер
    telegram/       проверка подписи initData
    storage/        миграции, SQL-запросы, сгенерированный sqlc-код
webapp/             Telegram Mini App (React + Vite)
openspec/           спецификации и изменения (spec-driven разработка)
deploy/             прод: docker compose, Caddyfile, скрипт деплоя
```

## Быстрый старт

Нужны Go 1.27.4+, Node 22+, Docker.

1. Создайте бота в [@BotFather](https://t.me/BotFather) (`/newbot`) и скопируйте токен.
2. Подготовьте окружение:
   ```sh
   cp .env.example .env   # впишите BOT_TOKEN
   make db-up
   ```
3. Запустите backend (миграции применятся сами, бот работает через long polling):
   ```sh
   make backend
   ```
4. Запустите Mini App:
   ```sh
   make webapp            # http://localhost:5173
   ```
   В обычном браузере приложение открывается с фейковым окружением Telegram: так удобно верстать.
   Запросы к API в этом режиме вернут 401, потому что подпись фейковая.
5. Чтобы открыть приложение в Telegram, нужен HTTPS. Поднимите туннель, например
   `cloudflared tunnel --url http://localhost:5173`, впишите адрес в `WEBAPP_URL` в `.env`,
   перезапустите backend и в @BotFather задайте его же: `/mybots` → бот → Bot Settings →
   Menu Button. Для отладки удобно включить [тестовое окружение](https://docs.telegram-mini-apps.com/platform/test-environment)
   или `Settings → Advanced → Experimental → Enable webview inspecting` в Telegram Desktop.

Остальные команды: `make help`.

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
