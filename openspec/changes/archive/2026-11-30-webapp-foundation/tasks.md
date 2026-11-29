# Tasks

## 1. Зависимости и структура

- [x] 1.1 Заменить `@telegram-apps/sdk-react` на `@tma.js/sdk-react`, добавить react-router, react-query, luxon, recharts, three, r3f, fontsource, vitest, playwright; `npm run build` проходит
- [x] 1.2 Скопировать макеты в `docs/design/mockups.html`; файл открывается в браузере

## 2. Дизайн и тема

- [x] 2.1 `src/design/tokens.ts` + генератор `tokens.css`; тест Vitest сверяет формулу шкалы боли с таблицей токенов
- [x] 2.2 Инициализация Telegram (theme, viewport, safe area, swipe), фолбэк светлой темы и `?theme=dark`; проверка скриншотом
- [x] 2.3 Строки интерфейса в `src/i18n/ru.ts`

## 3. Каркас

- [x] 3.1 Hash-роутер, layout с нижней навигацией, заглушки вкладок; переход между вкладками работает в `npm run dev`
- [x] 3.2 Хуки MainButton / BackButton / haptics; BackButton на вложенном экране возвращает назад
- [x] 3.3 Общие компоненты: Card, Chips, Toggle, Skeleton, ErrorState (с «Повторить»), EmptyState
- [x] 3.4 API-клиент на react-query и моковый режим `?mock=1` с данными макета; в моковом режиме нет запросов к `/api`

## 4. Тесты и CI

- [x] 4.1 Vitest: `npm test` проходит
- [x] 4.2 Playwright (тест написан; запуск требует `npx playwright install chromium`) `e2e/screens.spec.ts`: скриншоты вкладок в светлой и тёмной теме в `e2e/__screenshots__`
- [x] 4.3 `make test` запускает Vitest; CI webapp запускает `npm test`
