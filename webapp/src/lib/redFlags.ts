import type { AuraDuration, AuraType } from '../api/types';

/** Тревожные симптомы: при любом из них — спокойный совет срочно обратиться к врачу. */
export const RED_FLAGS = ['thunderclap', 'fever', 'weakness', 'speech'] as const;

export interface RedFlagInput {
  symptoms: readonly string[];
  auraTypes: readonly AuraType[];
  auraDuration: AuraDuration | null;
}

/** Есть ли тревожный признак: красный флаг в симптомах, аура дольше часа или с нарушением речи. */
export function hasRedFlag({ symptoms, auraTypes, auraDuration }: RedFlagInput): boolean {
  if (symptoms.some((x) => (RED_FLAGS as readonly string[]).includes(x))) return true;
  if (!symptoms.includes('aura')) return false;
  return auraDuration === 'gt60m' || auraTypes.includes('speech');
}
