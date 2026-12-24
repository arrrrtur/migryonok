import { describe, expect, it } from 'vitest';
import type { InsightSpan } from '../api/types';
import { conclusion } from './insights';

const span = (from: string, to: string, pain_days: number, filled_days: number, days: number): InsightSpan =>
  ({ from, to, pain_days, filled_days, days });
const dec = (pain: number, filled = 24) => span('2026-12-01', '2026-12-24', pain, filled, 24);
const nov = (pain: number, filled = 24) => span('2026-11-01', '2026-11-24', pain, filled, 24);

describe('вывод словами', () => {
  it.each([
    [5, 8, 'Болело реже: 5 дней вместо 8'],
    [8, 5, 'Болело чаще: 8 дней вместо 5'],
    [1, 1, 'Без перемен: 1 день с болью'],
    [0, 2, 'Болело реже: 0 дней вместо 2'],
  ])('%i против %i', (cur, prev, title) => {
    expect(conclusion({ months: [], comparison: { cur: dec(cur), prev: nov(prev), reliable: true } })).toEqual({
      title, notes: ['Сравниваем 1–24 декабря с теми же числами ноября.'],
    });
  });

  it('пропуски: цифры без «реже» и сколько заполнено', () => {
    expect(conclusion({ months: [], comparison: { cur: dec(2, 9), prev: nov(8), reliable: false } })).toEqual({
      title: '2 дня с болью, месяц назад было 8',
      notes: ['Сравниваем 1–24 декабря с теми же числами ноября.', 'Заполнено 9 из 24 дней в декабре и 24 из 24 дней в ноябре. Делать вывод рано.'],
    });
  });

  it('полные месяцы и разная длина', () => {
    const c = (cur: InsightSpan, prev: InsightSpan) => conclusion({ months: [], comparison: { cur, prev, reliable: true } }).notes[0];
    expect(c(span('2026-11-01', '2026-11-30', 1, 30, 30), span('2026-10-01', '2026-10-31', 2, 31, 31))).toBe('Сравниваем ноябрь и октябрь.');
    expect(c(span('2027-03-01', '2027-03-30', 1, 30, 30), span('2027-02-01', '2027-02-28', 2, 28, 28)))
      .toBe('Сравниваем 1–30 марта и 1–28 февраля.');
  });

  it('первый месяц дневника: только число дней', () => {
    const months = [{ month: '2026-12', days: 14, filled_days: 14, full: false, pain_days: 3, med_days: 0, attacks: 3, avg_intensity: 5, avg_duration_min: null }];
    expect(conclusion({ months, comparison: null })).toEqual({ title: '3 дня с болью в декабре', notes: [] });
  });
});
