import { pain as painTable, painTextHsl } from '../design/tokens';
import { t } from '../i18n/ru';

export type Pain = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10;

/** Приводит число к целому значению шкалы 0–10. */
export function clampPain(v: number): Pain {
  return Math.max(0, Math.min(10, Math.round(v))) as Pain;
}

/** Фон по шкале боли (CSS-переменная из токенов). */
export const painVar = (v: number) => `var(--mg-pain-${clampPain(v)})`;

/** Цвет цифры силы боли на светлом фоне. */
export const painTextVar = (v: number) => `var(--mg-pain-text-${clampPain(v)})`;

/** Hex-значение шкалы (для canvas/графиков, где переменные недоступны). */
export const painHex = (v: number) => painTable[clampPain(v)];

/** Цвет для дробной средней силы (графики): ближайшее значение шкалы. */
export const painHexAvg = (v: number) => painTable[clampPain(v)];

export const painLabel = (v: number) => t.pain.labels[clampPain(v)];

export { painTextHsl };
