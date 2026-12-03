# Design

## Данные

Миграция `20261203190300_preventive_course.sql`, только добавления:

- `medications.course_started_on date NULL`, `course_ended_on date NULL`,
  `CHECK (course_ended_on IS NULL OR course_started_on IS NOT NULL AND course_ended_on >= course_started_on)`.
  Даты локальные, без времени: «начал курс 1 октября».
- `reminders.interval_days smallint NULL CHECK (interval_days BETWEEN 2 AND 366)`,
  `last_dose_on date NULL`, `due_on date NULL`,
  `CHECK ((interval_days IS NULL) = (due_on IS NULL))`.
  `interval_days IS NULL` — прежний режим по `days_mask`. Вид остаётся `preventive_med`, поэтому
  уникальный индекс «одно напоминание на лекарство» продолжает работать.

Источник правды режима «раз в N дней»: `local_time + tz + interval_days + due_on` (дата ближайшего
приёма). `last_dose_on` — факт для текста («прошло 27 дней с прошлого, 1 декабря») и формы.
`next_fire_at` — по-прежнему кэш.

## Расчёт запуска

`reminders.NextDoseFireAt(lt, loc, due, interval, after)` — чистая функция: кандидаты — `due − 1`
(накануне) и `due` в `lt` по часам зоны; берётся первый строго после `after`. Если оба прошли, а
приём не отмечен, расписание продолжается следующим циклом `due + k·N`: пользователь, который не
нажимает кнопки, всё равно получит напоминание через месяц. Переходы на летнее время
обрабатывает тот же `resolveWallClock`, что и у ежедневных.

`reminders.DoseDay(fireAt, loc, due, interval)` по моменту отправки определяет дату приёма этого
цикла и «накануне или в день» — бот выбирает текст без лишних колонок.

`reminders.NextFor(r db.Reminder, after)` выбирает `NextFireAt` или `NextDoseFireAt` по
`interval_days`. Им пользуются воркер, смена таймзоны и сохранение напоминания: одна точка
расчёта вместо трёх.

## Ответы бота

Callback `dose:<medID>:<action>`:

- `done` — в одной транзакции приём без приступа «сейчас», `last_dose_on = сегодня`,
  `due_on = сегодня + N`, пересчёт `next_fire_at`.
- `tomorrow` — `due_on = завтра`, пересчёт.
- `earlier` — сообщение меняется на выбор: «Вчера», «2 дня назад», «3 дня назад» и кнопка Mini App
  «Другая дата» (форма лекарства).
- `on:YYYY-MM-DD` — как `done`, но приём на эту дату в `local_time` напоминания; дата не в будущем
  и не старше 31 дня.

## API (аддитивно)

- `Medication`: `course_started_on`, `course_ended_on` (YYYY-MM-DD | null);
  `reminder.interval_days`, `reminder.last_dose_on`, `reminder.next_dose_on`.
- `POST/PATCH /medications`: необязательные `course_started_on`, `course_ended_on` (явный null
  очищает).
- `PUT /medications/{id}/reminder`: необязательные `interval_days` (null — ежедневно, поле не
  пришло — режим не меняется) и `last_dose_on` (по умолчанию сегодня). Старое тело
  `{enabled, local_time}` работает как раньше.
- `GET /stats`: новое поле `courses` — не зависит от выбранного периода.

## «Было — стало»

`diary.CourseEffect(pain, course, today, first)` — чистая функция:

- исходный период — 3 месяца до старта, но не раньше начала дневника; нужен хотя бы месяц, иначе
  «было» не показывается;
- период курса — от старта до окончания или сегодня; карточка появляется, когда прошёл месяц;
- «в месяц» — дни с болью × 30 / длина периода в днях (периоды разной длины);
- процент — `round((стало − было) / было · 100)`, при «было» = 0 не считается;
- столбцы — месячные окна от даты старта (−3…−1 до курса, 0…n на курсе), последний может быть
  неполным;
- подпись — «обычно оценивают с врачом через 3 месяца», без оценки результата.

Пороги и окна покрыты табличными тестами.
