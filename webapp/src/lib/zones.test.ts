import { describe, expect, it } from 'vitest';
import { cycleZone, sideOf, zoneOf, zonesShort } from './zones';

const n = (x: number, y: number, z: number) => {
  const l = Math.hypot(x, y, z);
  return [x / l, y / l, z / l] as const;
};

describe('zoneOf: разметка единичной сферы', () => {
  it.each([
    [[0, 1, 0], 'crown'],
    [[0, 0.5, 0.86], 'fore_c'],
    [[0.4, 0.45, 0.8], 'fore_l'],
    [[-0.4, 0.45, 0.8], 'fore_r'],
    [[0, 0.1, 0.99], 'bridge'],
    [[0.3, 0.1, 0.95], 'eye_l'],
    [[-0.3, 0.1, 0.95], 'eye_r'],
    [[0.4, -0.4, 0.8], 'face_l'],
    [[0.9, 0.1, 0.3], 'temple_l'],
    [[-0.9, 0.1, 0.3], 'temple_r'],
    [[0.8, -0.5, 0], 'ear_l'],
    [[0.3, 0.2, -0.9], 'occ_l'],
    [[-0.3, -0.5, -0.8], 'neck_r'],
    [[0.45, 0.6, -0.1], 'par_l'],
  ] as const)('%j → %s', (p, want) => {
    expect(zoneOf(...n(...p))).toBe(want);
  });
});

describe('cycleZone: нет → болит → сильнее всего → снято', () => {
  it('три касания', () => {
    let z = cycleZone([], 'temple_l');
    expect(z).toEqual([{ id: 'temple_l', level: 1 }]);
    z = cycleZone(z, 'temple_l');
    expect(z).toEqual([{ id: 'temple_l', level: 2 }]);
    expect(cycleZone(z, 'temple_l')).toEqual([]);
  });

  it('эпицентр один', () => {
    let z = cycleZone(cycleZone([], 'temple_l'), 'temple_l');
    z = cycleZone(cycleZone(z, 'fore_c'), 'fore_c');
    expect(z).toEqual([{ id: 'temple_l', level: 1 }, { id: 'fore_c', level: 2 }]);
  });
});

describe('сторона боли', () => {
  it.each([
    [[], null],
    [['temple_l', 'eye_l'], 'left'],
    [['temple_r'], 'right'],
    [['temple_l', 'temple_r'], 'both'],
    [['fore_c', 'crown'], 'center'],
    [['fore_c', 'eye_r'], 'right'],
  ] as const)('%j → %s', (ids, want) => {
    expect(sideOf(ids.map((id) => ({ id, level: 1 as const })))).toBe(want);
  });

  it('короткая подпись', () => {
    expect(zonesShort([{ id: 'temple_l', level: 2 }, { id: 'temple_r', level: 1 }])).toBe('Виски');
    expect(zonesShort([{ id: 'temple_l', level: 2 }])).toBe('Левый висок');
    expect(zonesShort([{ id: 'fore_c', level: 1 }])).toBe('Лоб');
  });
});
