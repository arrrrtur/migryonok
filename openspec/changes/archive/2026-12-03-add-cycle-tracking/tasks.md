# Tasks

## 1. Backend

- [x] 1.1 Миграция: `users.track_cycle boolean NOT NULL DEFAULT false`, таблица `cycle_starts` с каскадным удалением, down-миграция
- [x] 1.2 Запросы `cycle.sql` и `SetUserTrackCycle`, `make sqlc`
- [x] 1.3 `diary.CycleWindow` и `diary.CycleAttacks` — чистые функции окна −2…+3, табличные тесты
- [x] 1.4 `GET/PATCH /me`: поле `track_cycle`
- [x] 1.5 `PUT/DELETE /cycle/starts/{date}`: проверка даты, 422 для будущей, идемпотентность
- [x] 1.6 `GET /calendar`: `cycle_start` у дня при включённом отслеживании
- [x] 1.7 `GET /stats`: необязательное поле `cycle` при включённом отслеживании

## 2. Webapp

- [x] 2.1 Типы и клиент API, мок-сервер и моковые отметки
- [x] 2.2 Переключатель «Отслеживать цикл» в настройках
- [x] 2.3 Календарь: точка цикла, легенда, карточка «Месячные начались …»
- [x] 2.4 «Динамика»: карточка доли приступов около начала месячных
- [x] 2.5 Тексты в `ru.ts`, тест расчёта в `lib/diary`, e2e-скриншоты

## 3. Проверка

- [x] 3.1 `make lint`, `make test`, `make specs`
