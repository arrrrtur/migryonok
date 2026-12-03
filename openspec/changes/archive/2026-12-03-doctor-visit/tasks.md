# Tasks

## 1. БД

- [x] 1.1 Миграция `20261203190400_doctor_visit`: `midas_results`, `doctor_visits`, `visit_questions`, `doctor_links`, вид `visit_prep` (Up и Down)
- [x] 1.2 Запросы sqlc в `queries/midas.sql`, `queries/visit.sql`, `queries/doctor_links.sql`, `make sqlc`

## 2. Логика

- [x] 2.1 `diary.MIDASScore`, `diary.MIDASDue` с табличными тестами
- [x] 2.2 `reminders.VisitPrepAt` с табличными тестами (Москва, Берлин через переход, меньше 3 дней)
- [x] 2.3 Токен ссылки: генерация, хэш, проверка формата, тесты

## 3. Backend

- [x] 3.1 `reportData` вынести из `buildReport`; блок «К приёму» в PDF
- [x] 3.2 HTML-версия отчёта для страницы врача
- [x] 3.3 API MIDAS
- [x] 3.4 API приёма и вопросов, напоминание `visit_prep` в транзакции
- [x] 3.5 API ссылки и публичная страница `/d/{token}` с заголовками безопасности
- [x] 3.6 Бот: текст напоминания `visit_prep`, кнопка «К врачу»
- [x] 3.7 Тесты хендлеров без БД (валидация, 404 ссылки)

## 4. Webapp

- [x] 4.1 Типы, клиент, хуки, моки
- [x] 4.2 Экран «К врачу», кнопка на «Динамике», `screen=visit`
- [x] 4.3 Экран MIDAS
- [x] 4.4 Общий хук отправки PDF
- [x] 4.5 Скриншоты e2e `visit`, `midas`

## 5. Окружение

- [x] 5.1 Caddy и Vite проксируют `/d/*`
- [x] 5.2 `make lint`, `make test`, `make specs`
