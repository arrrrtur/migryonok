# Tasks

## 1. БД

- [ ] 1.1 Миграция `00006_doctor_visit`: `midas_results`, `doctor_visits`, `visit_questions`, `doctor_links`, вид `visit_prep` (Up и Down)
- [ ] 1.2 Запросы sqlc в `queries/midas.sql`, `queries/visit.sql`, `queries/doctor_links.sql`, `make sqlc`

## 2. Логика

- [ ] 2.1 `diary.MIDASScore`, `diary.MIDASDue` с табличными тестами
- [ ] 2.2 `reminders.VisitPrepAt` с табличными тестами (Москва, Берлин через переход, меньше 3 дней)
- [ ] 2.3 Токен ссылки: генерация, хэш, проверка формата, тесты

## 3. Backend

- [ ] 3.1 `reportData` вынести из `buildReport`; блок «К приёму» в PDF
- [ ] 3.2 HTML-версия отчёта для страницы врача
- [ ] 3.3 API MIDAS
- [ ] 3.4 API приёма и вопросов, напоминание `visit_prep` в транзакции
- [ ] 3.5 API ссылки и публичная страница `/d/{token}` с заголовками безопасности
- [ ] 3.6 Бот: текст напоминания `visit_prep`, кнопка «К врачу»
- [ ] 3.7 Тесты хендлеров без БД (валидация, 404 ссылки)

## 4. Webapp

- [ ] 4.1 Типы, клиент, хуки, моки
- [ ] 4.2 Экран «К врачу», кнопка на «Динамике», `screen=visit`
- [ ] 4.3 Экран MIDAS
- [ ] 4.4 Общий хук отправки PDF
- [ ] 4.5 Скриншоты e2e `visit`, `midas`

## 5. Окружение

- [ ] 5.1 Caddy и Vite проксируют `/d/*`
- [ ] 5.2 `make lint`, `make test`, `make specs`
