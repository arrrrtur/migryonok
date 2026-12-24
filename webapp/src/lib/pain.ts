import { t } from '../i18n/ru';

export type Pain = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10;

/** Приводит число к целому значению шкалы 0–10. */
export function clampPain(v: number): Pain {
  return Math.max(0, Math.min(10, Math.round(v))) as Pain;
}

/** Фон по шкале боли (CSS-переменная из токенов). */
export const painVar = (v: number) => `var(--mg-pain-${clampPain(v)})`;

/** Фон по шкале и читаемая на нём цифра. */
export const painStyle = (v: number) => ({ background: painVar(v), color: `var(--mg-pain-ink-${clampPain(v)})` });

export const painLabel = (v: number) => t.pain.labels[clampPain(v)];
