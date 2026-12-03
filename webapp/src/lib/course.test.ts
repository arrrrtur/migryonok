import { describe, expect, it } from 'vitest';
import { computeCourse, nextDose } from './course';

/** n дней с болью силы 5 подряд с 1-го числа каждого месяца, как в internal/diary/course_test.go. */
function history(months: [string, number][]) {
  const pain = new Map<string, number>();
  for (const [m, n] of months) {
    for (let i = 1; i <= n; i++) pain.set(`${m}-${String(i).padStart(2, '0')}`, 5);
  }
  return pain;
}

const pain = history([['2026-07', 9], ['2026-08', 10], ['2026-09', 9], ['2026-10', 5], ['2026-11', 3]]);
const bars = (c: ReturnType<typeof computeCourse>) =>
  c!.bars.map((b) => `${b.on_course ? '|' : ''}${b.label}:${b.pain_days}`).join(' ');

describe('computeCourse', () => {
  it('два месяца на курсе', () => {
    const c = computeCourse(pain, { started: '2026-10-01', ended: null }, '2026-11-30', '2026-06-01');
    expect(c).toMatchObject({ before_per_month: 9.1, after_per_month: 3.9, change_pct: -57, months_to_review: 1, course_days: 61 });
    expect(bars(c)).toBe('июл:9 авг:10 сен:9 |окт:5 |нояб:3');
  });

  it('меньше месяца на курсе — карточки нет', () => {
    expect(computeCourse(pain, { started: '2026-11-10', ended: null }, '2026-11-30', '2026-06-01')).toBeNull();
  });

  it('дневник до курса короче месяца — без «до курса»', () => {
    const c = computeCourse(pain, { started: '2026-10-01', ended: null }, '2026-11-30', '2026-09-20');
    expect(c).toMatchObject({ before_per_month: null, change_pct: null, after_per_month: 3.9 });
    expect(bars(c)).toBe('сен:9 |окт:5 |нояб:3');
  });

  it('курс закончен: рост без вердикта и без подсказки о сроке', () => {
    const c = computeCourse(pain, { started: '2026-08-01', ended: '2026-09-30' }, '2026-11-30', '2026-01-01');
    expect(c).toMatchObject({ before_per_month: 2.9, after_per_month: 9.3, change_pct: 218, months_to_review: 0 });
  });

  it('неполный последний месяц', () => {
    const c = computeCourse(pain, { started: '2026-09-15', ended: null }, '2026-11-30', '2026-01-01');
    expect(c).toMatchObject({ before_per_month: 9.1, after_per_month: 3.1, change_pct: -66, course_days: 77 });
    expect(c!.bars.at(-1)).toMatchObject({ label: 'нояб', partial: true });
  });
});

describe('nextDose', () => {
  it('28 дней после 12 ноября — 10 декабря', () => expect(nextDose('2026-11-12', 28)).toBe('2026-12-10'));
  it('12 недель через смену года', () => expect(nextDose('2026-11-01', 84)).toBe('2027-01-24'));
});
