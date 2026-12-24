import type { Character, DurationBucket, Radiate, SidePattern } from '../api/types';
import { t } from '../i18n/ru';

/** Сводка свёрнутого блока «Подробнее о боли»: выбранное строчными через запятую. */
export function detailsSummary(d: {
  side: SidePattern | null;
  radiates: readonly Radiate[];
  character: readonly Character[];
  bucket: DurationBucket | null;
  note: string;
}): string {
  const parts = [
    d.side && t.record.sidePattern[d.side],
    ...d.radiates.map((r) => t.record.radiates[r]),
    ...d.character.map((c) => t.record.characters[c]),
    d.bucket ? t.record.durations[d.bucket] : t.today.endUnknown,
    d.note.trim() && t.record.noteShort,
  ].filter(Boolean) as string[];
  return parts.map((p) => p.toLowerCase()).join(', ');
}
