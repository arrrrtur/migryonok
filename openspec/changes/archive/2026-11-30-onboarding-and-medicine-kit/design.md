# Design

## Context

Схема из `00001_init.sql`: `medications.class IN (analgesic, triptan, preventive, other)`,
`default_dose`; напоминания `reminders` с `kind = preventive_med` и `medication_id`; `users.onboarded`,
`users.write_access`. `GET /me` и `PUT /me/timezone` уже есть.

## Goals / Non-Goals

**Goals:** онбординг и аптечка на реальном API; Settings как вход в аптечку и уведомления.

**Non-Goals:** экран уведомлений (этап 8), приёмы лекарств в записи (этап 3).

## Decisions

- **API отдаёт `kind`, в БД остаётся колонка `class`.** Миграция 00002 расширяет CHECK значением
  `nsaid` и добавляет `monthly_limit_days smallint NULL`. Переименование колонки не даёт пользы и
  ломает sqlc-код.
- **`POST /onboarding` — одна транзакция:** таймзона, лекарства, `daily_checkin` (маска 127,
  `next_fire_at` через `reminders.NextFireAt`), `weekly_summary` (вс 20:00), `onboarded = true`.
  Повторный вызов не создаёт дубли напоминаний: существующее `daily_checkin` обновляется.
  Если `write_access = false`, напоминания создаются выключенными.
- **Лимиты по умолчанию** считаются на сервере по типу, если клиент не прислал свой.
- **`days_this_month`** — `count(DISTINCT local_date)` по `med_intakes` за текущий месяц в зоне
  пользователя; считается одним запросом для всей аптечки.
- **Напоминание профилактики:** `PUT /medications/{id}/reminder {enabled, local_time}` создаёт или
  обновляет `preventive_med` и пересчитывает `next_fire_at`.
- **`DELETE /me`** удаляет строку `users`: остальное уходит каскадом. Тот же код вызывает бот на
  `/delete` (этап 8).
- **Фронт:** онбординг на отдельном маршруте без вкладок; MainButton «Дальше / Начать»;
  `requestWriteAccess` перед завершением, если бот не может писать пользователю.

## Risks / Trade-offs

- [Чипы популярных лекарств угадывают тип] → тип и лимит потом правятся в аптечке.
