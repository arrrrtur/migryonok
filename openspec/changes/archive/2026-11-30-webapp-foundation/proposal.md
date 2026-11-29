# Proposal

## Why

В `webapp/` лежит одноэкранная заготовка: нет навигации, дизайн-токенов из макета, моковых данных
и скриншотных тестов. Все следующие экраны из ТЗ (`context/spec.md`, раздел 9, этап 1) строятся
поверх общего каркаса, поэтому его нужно сделать первым. Заодно SDK `@telegram-apps/sdk-react`
не обновлялся с декабря 2025 года: проект tma.js продолжает его как `@tma.js/sdk-react`.

## What Changes

- Переход с `@telegram-apps/sdk-react` на `@tma.js/sdk-react` (React 19). UI-кит
  `@telegram-apps/telegram-ui` не берём: он заброшен и требует React 18; свои компоненты по макету
  на CSS-переменных темы Telegram.
- Дизайн-токены из макета в `webapp/src/design/tokens.ts` и сгенерированный `tokens.css`.
- Тема только из `themeParams` Telegram, фолбэк вне Telegram — светлая тема.
- Hash-роутинг, нижняя навигация «Сегодня / Календарь / Динамика / Настройки», BackButton на
  вложенных экранах.
- Общие состояния экрана: скелетон загрузки, ошибка с «Повторить», пустое состояние.
- Тексты интерфейса в `src/i18n/ru.ts`.
- Режим моковых данных `?mock=1` с данными из макета (10 приступов в ноябре 2026).
- Vitest для логики, Playwright `e2e/screens.spec.ts` со скриншотами в светлой и тёмной теме.
- Шрифты Inter и Manrope локально (`@fontsource`, `font-display: swap`).
- Копия макетов в `docs/design/mockups.html`.

## Capabilities

### New Capabilities
- `webapp-shell`: каркас Mini App — тема Telegram, навигация, нативные кнопки, состояния экранов,
  моковый режим.

### Modified Capabilities

## Impact

- `webapp/`: зависимости, структура `src/`, конфиг Vite, тесты.
- `Makefile`, CI: шаги `npm test` (Vitest) и сборка.
- Backend не меняется.
