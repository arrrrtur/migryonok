import { t } from '../i18n/ru';
import { haptic } from '../telegram/init';

/**
 * Ползунок силы боли 0–10 — один компонент для записи и тихого режима (variant="quiet":
 * приглушённая дорожка, тёмный бегунок). Вибрация на каждом шаге.
 */
export function PainSlider({
  value, onChange, variant = 'default', ariaLabel = t.pain.aria,
}: {
  value: number;
  onChange: (v: number) => void;
  variant?: 'default' | 'quiet';
  ariaLabel?: string;
}) {
  return (
    <input
      type="range"
      className={`pain-range ${variant === 'quiet' ? 'pain-range--quiet' : ''}`}
      min={0}
      max={10}
      step={1}
      value={value}
      aria-label={ariaLabel}
      aria-valuetext={`${value}, ${t.pain.labels[value]}`}
      onChange={(e) => {
        const v = Number(e.target.value);
        if (v !== value) {
          haptic.selection();
          onChange(v);
        }
      }}
    />
  );
}
