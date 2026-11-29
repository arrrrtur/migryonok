import type { Zone, ZoneId } from '../api/types';
import { t } from '../i18n/ru';

export const ZONE_IDS = Object.keys(t.head.zones) as ZoneId[];

export const zoneName = (id: ZoneId) => t.head.zones[id];

/**
 * Зона по точке единичной сферы (x вправо от зрителя = левая сторона пациента, y вверх,
 * z к зрителю). Правила из ТЗ, раздел 4.3.1; тот же порядок в шейдере 3D-головы.
 */
export function zoneOf(x: number, y: number, z: number): ZoneId {
  const s = x > 0 ? '_l' : '_r';
  const ax = Math.abs(x);
  if (y > 0.8) return 'crown';
  if (z > 0.5 && y > 0.28) return ax < 0.14 ? 'fore_c' : (`fore${s}` as ZoneId);
  if (z > 0.7 && y > -0.05) return ax < 0.13 ? 'bridge' : (`eye${s}` as ZoneId);
  if (z > 0.3 && y <= -0.05) return `face${s}` as ZoneId;
  if (ax > 0.62 && y > -0.15 && z > -0.45) return `temple${s}` as ZoneId;
  if (ax > 0.55 && y <= -0.15) return `ear${s}` as ZoneId;
  if (z <= -0.3) return (y < -0.25 ? `neck${s}` : `occ${s}`) as ZoneId;
  return `par${s}` as ZoneId;
}

/**
 * Касание зоны: нет → «болит» → «сильнее всего» → снято. Эпицентр только один: новый
 * эпицентр понижает прежний до «болит».
 */
export function cycleZone(zones: Zone[], id: ZoneId): Zone[] {
  const cur = zones.find((z) => z.id === id)?.level ?? 0;
  const next = (cur + 1) % 3;
  const rest = zones.filter((z) => z.id !== id);
  if (next === 0) return rest;
  const demoted = next === 2 ? rest.map((z) => (z.level === 2 ? { ...z, level: 1 as const } : z)) : rest;
  return [...demoted, { id, level: next as 1 | 2 }];
}

export type Side = 'left' | 'right' | 'both' | 'center' | null;

export function sideOf(zones: Zone[]): Side {
  if (!zones.length) return null;
  const l = zones.some((z) => z.id.endsWith('_l'));
  const r = zones.some((z) => z.id.endsWith('_r'));
  if (l && r) return 'both';
  if (l) return 'left';
  if (r) return 'right';
  return 'center';
}

/** Эпицентр первым, затем в порядке отметки. */
export const sortZones = (zones: Zone[]) => [...zones].sort((a, b) => b.level - a.level);

/** Короткая подпись для списков: «Виски», «Лоб», «Левый висок» … */
export function zonesShort(zones: Zone[]): string {
  if (!zones.length) return '';
  const ids = new Set(zones.map((z) => z.id));
  const group = (l: ZoneId, r: ZoneId, both: string) =>
    ids.has(l) && ids.has(r) ? both : ids.has(l) ? zoneName(l) : ids.has(r) ? zoneName(r) : null;
  const main = sortZones(zones)[0].id;
  if (main.startsWith('temple')) return group('temple_l', 'temple_r', 'Виски')!;
  if (main.startsWith('fore') || main === 'bridge') return 'Лоб';
  if (main.startsWith('occ') || main.startsWith('neck')) return 'Затылок';
  if (main.startsWith('eye')) return group('eye_l', 'eye_r', 'Глаза')!;
  return zoneName(main);
}
