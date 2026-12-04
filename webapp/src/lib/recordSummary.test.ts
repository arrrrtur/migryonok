import { describe, expect, it } from 'vitest';
import { detailsSummary } from './recordSummary';

const base = { side: null, radiates: [], character: [], bucket: 'ongoing', note: '' } as const;

describe('detailsSummary', () => {
  it.each([
    ['только длительность', base, 'идёт сейчас'],
    ['сторона и характер', { ...base, side: 'always_same', character: ['pulsating'] }, 'всегда одна сторона, пульсирующая, идёт сейчас'],
    ['иррадиация и несколько характеров',
      { ...base, radiates: ['eye'], character: ['pressing', 'dull'], bucket: '1to4h' },
      'отдаёт в глаз, давящая, тупая, 1–4 ч'],
    ['заметка', { ...base, bucket: 'lt1h', note: 'после кофе' }, '< 1 ч, заметка'],
    ['пустая заметка не считается', { ...base, note: '   ' }, 'идёт сейчас'],
  ] as const)('%s', (_, d, want) => {
    expect(detailsSummary({ ...d, radiates: [...d.radiates], character: [...d.character] })).toBe(want);
  });
});
