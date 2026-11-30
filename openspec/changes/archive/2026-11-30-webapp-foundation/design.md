# Design

## Context

`webapp/` — Vite 8 + React 19 + TypeScript, один экран и `@telegram-apps/sdk-react` 3.3.9.
ТЗ (`context/spec.md`) предлагает React 18 + `@telegram-apps/telegram-ui`, но в репозитории уже
React 19, а актуальные `@react-three/fiber` 9 и `react-router` 8 требуют React 19.

## Goals / Non-Goals

**Goals:** каркас, на который ложатся экраны следующих изменений; токены как единственный
источник цветов; воспроизводимые скриншоты.

**Non-Goals:** сами экраны (кроме заглушек вкладок), реальные запросы новых эндпоинтов.

## Decisions

- **SDK: `@tma.js/sdk-react`.** Пакеты `@telegram-apps/*` с декабря 2025 не выпускаются, проект
  продолжается под `@tma.js/*` (3.x, октябрь 2026). API тот же (signals, `mountSync`,
  `bindCssVars`), поэтому переход механический. Все вызовы bridge — через `isAvailable()` /
  `ifAvailable()`: в старых клиентах части методов нет.
- **Без `@telegram-apps/telegram-ui`.** Последняя версия 2.1.13 требует React 18 и не
  обновляется. Макет нарисован своими стилями (чипы, карточки, переключатели), поэтому свои
  компоненты на `--tg-theme-*` ближе к макету и легче. Альтернатива — `--legacy-peer-deps`:
  неподдерживаемая комбинация, отвергнута.
- **Токены.** `src/design/tokens.ts` — источник; `scripts/gen-tokens.ts` (Node с type stripping)
  пишет `src/design/tokens.css` с переменными `--mg-*`. Цвета шкалы боли считаются формулой из
  токенов и проверяются тестом на совпадение с таблицей.
- **Роутинг.** `react-router` 8, `createHashRouter`: у Mini App нет серверных путей. Вкладки —
  корневой layout с `<Outlet/>` и нижней навигацией; вложенные экраны — без навигации, с
  BackButton.
- **Данные.** `@tanstack/react-query`; клиент `api()` с заголовками `Authorization: tma …` и
  `X-Timezone`. В моковом режиме клиент отвечает из `src/mock/` (in-memory), сеть не трогает.
- **Тема вне Telegram.** В dev и в моковом режиме `mockTelegramEnv` подставляет themeParams;
  параметр `?theme=dark` выбирает тёмную тему Telegram (нужен Playwright).
- **Шрифты.** `@fontsource/inter` и `@fontsource/manrope` (локально, `font-display: swap`),
  без запросов к Google Fonts — данные о здоровье, никаких сторонних запросов.
- **Новое из Bot API 8+:** безопасные отступы `safeAreaInset`/`contentSafeAreaInset` через
  CSS-переменные viewport, `swipeBehavior.disableVertical()` — чтобы ползунок и 3D-голова не
  закрывали приложение свайпом.
- **Тесты.** Vitest для `src/lib/**`; Playwright `e2e/screens.spec.ts` поднимает `vite preview`,
  ширина 390 px, обе темы, скриншоты в `e2e/__screenshots__`.

## Risks / Trade-offs

- [Свои компоненты вместо кита] → небольшой набор (Card, Chips, Toggle, Cell, Stepper, Skeleton),
  все цвета из токенов.
- [Playwright требует скачать Chromium] → `npx playwright install chromium`, в CI отдельным шагом
  не включаем, пока скриншоты делаются локально для PR.
