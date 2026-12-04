import { describe, expect, it } from 'vitest';
import { cycleZone, isBackZone, isWhole, miniView, sideOf, toggleWhole, ZONE_IDS, zoneOf, zonesShort } from './zones';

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
    [[0.4, -0.25, 0.85], 'face_l'],
    [[0.3, -0.55, 0.75], 'jaw_l'],
    [[-0.3, -0.55, 0.75], 'jaw_r'],
    [[0.9, 0.1, 0.3], 'temple_l'],
    [[-0.9, 0.1, 0.3], 'temple_r'],
    [[0.85, 0.1, -0.4], 'behind_ear_l'],
    [[-0.85, 0.1, -0.4], 'behind_ear_r'],
    [[0.85, -0.3, -0.35], 'behind_ear_l'],
    [[0.8, -0.5, 0], 'ear_l'],
    [[0.2, -0.8, -0.5], 'nape_l'],
    [[-0.2, -0.8, -0.5], 'nape_r'],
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

describe('toggleWhole: «Вся голова»', () => {
  it('отмечает все зоны и сохраняет эпицентр', () => {
    const z = toggleWhole([{ id: 'temple_l', level: 2 }]);
    expect(z).toHaveLength(ZONE_IDS.length);
    expect(isWhole(z)).toBe(true);
    expect(z.filter((x) => x.level === 2)).toEqual([{ id: 'temple_l', level: 2 }]);
    expect(zonesShort(z)).toBe('Вся голова');
  });

  it('второе нажатие снимает все отметки', () => {
    expect(toggleWhole(toggleWhole([]))).toEqual([]);
  });
});

describe('miniView: сторона миниатюры', () => {
  it.each([
    [[], 'front'],
    [[{ id: 'temple_l', level: 1 }], 'front'],
    [[{ id: 'occ_l', level: 1 }], 'back'],
    [[{ id: 'temple_l', level: 1 }, { id: 'nape_r', level: 2 }], 'back'],
    [[{ id: 'behind_ear_r', level: 1 }, { id: 'fore_c', level: 2 }], 'front'],
  ] as const)('%j → %s', (zones, want) => {
    expect(miniView([...zones])).toBe(want);
  });

  it('isBackZone', () => {
    expect(ZONE_IDS.filter(isBackZone)).toHaveLength(10);
  });
});
