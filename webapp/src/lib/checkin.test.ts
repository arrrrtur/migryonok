import { describe, expect, it } from 'vitest';
import { dayFactorsText, sleepBucket } from './checkin';

describe('sleepBucket', () => {
  it.each([
    [0, 'lt6'], [5, 'lt6'], [5.9, 'lt6'], [6, '6to8'], [7, '6to8'], [8, '6to8'], [8.5, 'gt8'], [9, 'gt8'],
  ] as const)('%s ч → %s', (h, want) => {
    expect(sleepBucket(h)).toBe(want);
  });
});

describe('dayFactorsText', () => {
  it.each([
    [{ sleep_hours: 7, stress: 1 }, 'Сон: 6–8 ч · Стресс: низкий'],
    [{ sleep_hours: 5 }, 'Сон: меньше 6 ч'],
    [{ stress: 3 }, 'Стресс: высокий'],
    [{ sleep_hours: 9, stress: 0 }, 'Сон: больше 8 ч · Стресс: нет'],
    [{}, null],
    [{ sleep_hours: null, stress: null }, null],
  ])('%j', (d, want) => {
    expect(dayFactorsText(d)).toBe(want);
  });
});
