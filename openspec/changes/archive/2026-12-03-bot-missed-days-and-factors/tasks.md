# Tasks

## 1. Данные

- [x] 1.1 Миграция 20261203190200_checkin_factors: `users.notify_checkin_factors`, `users.missed_asked_through` (с Down)
- [x] 1.2 Запросы: пропущенные дни без боли, сон, стресс, флаг и маркер; `DayLogs` отдаёт сон и стресс; sqlc

## 2. Логика

- [x] 2.1 `diary.MissedDays` и корзины сна/стресса + табличные тесты

## 3. Бот

- [x] 3.1 Вопрос о пропущенных днях в `daily_checkin`, обработчик ответа, маркер
- [x] 3.2 Сон и стресс после «Не болит», «больше не спрашивать»
- [x] 3.3 Тесты текстов и разбора callback

## 4. API и Mini App

- [x] 4.1 `checkin_factors` в `GET/PATCH /api/reminders`, `sleep_hours`/`stress` в календаре
- [x] 4.2 Переключатель на экране «Уведомления», сон и стресс в карточке дня, `screen=calendar`
- [x] 4.3 Моки и скриншоты e2e
