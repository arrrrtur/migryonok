# Tasks

## 1. Backend

- [x] 1.1 Миграция (имя с временной меткой, goose с out-of-order): `impact`, `aura_types`, `aura_duration`, `aura_timing`, CHECK симптомов с `vomiting` и `worse_on_activity`; Down убирает новые значения
- [x] 1.2 Запросы CreateAttack/UpdateAttack с новыми полями, `make sqlc`
- [x] 1.3 `diary`: списки значений, `HasAura`, `WarnPills` с 8 дней без триптанов, табличные тесты
- [x] 1.4 `httpapi`: поля в `attackJSON`/`attackInput`, проверка, PATCH (явный null очищает), тесты
- [x] 1.5 `GET /api/today`: необязательное `pill_days.warning`

## 2. Webapp

- [x] 2.1 Типы API, моки, `pillWarning` с 8 дней, тесты
- [x] 2.2 Экран записи: «Как боль мешала делам», новые симптомы с подсказкой, подробности ауры и предупреждение (`lib/redFlags.ts`)
- [x] 2.3 Главная: предупреждение в карточке «Дни с таблетками»
- [x] 2.4 Тексты в `ru.ts`, скриншоты e2e

## 3. Проверка

- [x] 3.1 `make lint`, `make test`, `make specs`
