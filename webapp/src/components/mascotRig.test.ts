import { describe, expect, it } from 'vitest';
import { faceOf, painParam, resolveMode, targetsFor } from './mascotRig';

describe('маскот: состояние по шкале боли', () => {
  it.each([
    [0, 'no_pain'], [1, 'light'], [3, 'light'], [4, 'medium'], [6, 'medium'], [7, 'strong'], [10, 'strong'],
  ] as const)('боль %i → %s', (v, face) => {
    expect(faceOf(resolveMode('calm', v))).toBe(face);
  });

  it.each([
    ['calm', undefined, { kind: 'pain', v: 0 }],
    ['hurt', undefined, { kind: 'pain', v: 8 }],
    ['quiet', undefined, { kind: 'pain', v: 6 }],
    ['quiet', 3, { kind: 'pain', v: 3 }],
    ['happy', 5, { kind: 'happy' }],
    ['pill', 7, { kind: 'pill' }],
    ['sleep', undefined, { kind: 'sleep' }],
    ['calm', 12, { kind: 'pain', v: 10 }],
    ['calm', -2, { kind: 'pain', v: 0 }],
  ] as const)('%s + боль %s', (state, pain, mode) => {
    expect(resolveMode(state, pain)).toEqual(mode);
  });

  it('радость использует радостную мордочку', () => {
    expect(faceOf({ kind: 'happy' })).toBe('pill');
  });
});

describe('маскот: цели анимации', () => {
  it('между опорными точками уши опускаются линейно', () => {
    expect(painParam('ear', 0)).toBe(0);
    expect(painParam('ear', 2)).toBe(6);
    expect(painParam('ear', 1)).toBeCloseTo(3);
    expect(painParam('ear', 8.5)).toBe(28);
    expect(painParam('ear', 10)).toBe(28);
  });

  it('уши опускаются монотонно с ростом боли', () => {
    const ears = Array.from({ length: 11 }, (_, v) => painParam('ear', v));
    for (let i = 1; i < ears.length; i++) expect(ears[i]).toBeGreaterThanOrEqual(ears[i - 1]);
  });

  it.each([
    [0, { upL: 0, upR: 0, drop: 0, pain: 0 }],
    [5, { upL: 1, upR: 0, drop: 1, pain: 0 }],
    [8, { upL: 1, upR: 1, drop: 1, pain: 1 }],
  ] as const)('боль %i: лапы и эффекты', (v, want) => {
    expect(targetsFor({ kind: 'pain', v })).toMatchObject(want);
  });

  it('таблетка: обнимает капсулу, искорки', () => {
    expect(targetsFor({ kind: 'pill' })).toMatchObject({ hug: 1, prop: 1, spark: 1, upL: 0, upR: 0, zzz: 0 });
  });

  it('сон: «Z», лапы опущены', () => {
    expect(targetsFor({ kind: 'sleep' })).toMatchObject({ zzz: 1, hug: 0, upL: 0, spark: 0 });
  });
});
