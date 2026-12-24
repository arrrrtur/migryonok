import type { Medication } from '../api/types';

/** Обезболивающие для выбора: без архива и профилактики. */
export const painMeds = (meds: Medication[]) => meds.filter((m) => !m.archived && m.kind !== 'preventive');
