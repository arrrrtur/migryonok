# Tasks

## 1. Backend

- [ ] 1.1 Миграция: `users.track_cycle boolean NOT NULL DEFAULT false`, таблица `cycle_starts` с каскадным удалением, down-миграция
- [ ] 1.2 Запросы `cycle.sql` и `SetUserTrackCycle`, `make sqlc`
- [ ] 1.3 `diary.CycleWindow` и `diary.CycleAttacks` — чистые функции окна −2…+3, табличные тесты
- [ ] 1.4 `GET/PATCH /me`: поле `track_cycle`
- [ ] 1.5 `PUT/DELETE /cycle/starts/{date}`: проверка даты, 422 для будущей, идемпотентность
- [ ] 1.6 `GET /calendar`: `cycle_start` у дня при включённом отслеживании
- [ ] 1.7 `GET /stats`: необязательное поле `cycle` при включённом отслеживании

## 2. Webapp

- [ ] 2.1 Типы и клиент API, мок-сервер и моковые отметки
- [ ] 2.2 Переключатель «Отслеживать цикл» в настройках
- [ ] 2.3 Календарь: точка цикла, легенда, карточка «Месячные начались …»
- [ ] 2.4 «Динамика»: карточка доли приступов около начала месячных
- [ ] 2.5 Тексты в `ru.ts`, тест расчёта в `lib/diary`, e2e-скриншоты

## 3. Проверка

- [ ] 3.1 `make lint`, `make test`, `make specs`
