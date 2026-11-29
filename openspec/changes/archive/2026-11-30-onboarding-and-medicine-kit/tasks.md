# Tasks

## 1. Backend

- [x] 1.1 Миграция 00002 (`nsaid`, `monthly_limit_days`) и запросы sqlc; `make sqlc` без ручных правок
- [x] 1.2 `PATCH /me`, `DELETE /me`, `write_access` в `GET /me`; тест хендлеров
- [x] 1.3 `POST /onboarding` в транзакции; интеграционный тест (пропуск лекарств, повторный вызов)
- [x] 1.4 `GET/POST/PATCH /medications`, `PUT /medications/{id}/reminder`, лимиты по умолчанию, `days_this_month`; интеграционный тест

## 2. Webapp

- [x] 2.1 Онбординг из трёх шагов по макету с MainButton и requestWriteAccess; проверка в `?mock=1&onboarding=1`
- [x] 2.2 Экран «Настройки»: аптечка, уведомления, часовой пояс, удаление данных
- [x] 2.3 Аптечка и форма лекарства (тип, доза, лимит, архив, напоминание профилактики)
- [x] 2.4 Моковый сервер и скриншоты онбординга, настроек, аптечки в e2e; `npm test`, `npm run build`, `make lint` проходят
