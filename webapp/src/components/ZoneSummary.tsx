import type { Zone, ZoneId } from '../api/types';
import { t } from '../i18n/ru';
import { isWhole, sideOf, sortZones, zoneName } from '../lib/zones';

/**
 * Кнопка «Вся голова», чипы выбранных зон (× снимает) и строка «Сторона: …» под головой.
 * Когда отмечена вся голова, вместо всех чипов показываем один «Вся голова» и эпицентр.
 */
export function ZoneSummary({ zones, onRemove, onWhole }: {
  zones: Zone[];
  onRemove: (id: ZoneId) => void;
  onWhole: () => void;
}) {
  const side = sideOf(zones);
  const whole = isWhole(zones);
  const chips = whole ? zones.filter((z) => z.level === 2) : sortZones(zones);
  return (
    <>
      <div className="zl3">
        <button type="button" className={`whole${whole ? ' on' : ''}`} aria-pressed={whole}
          aria-label={whole ? t.head.removeAria(t.head.whole) : t.head.wholeAria} onClick={onWhole}>
          {t.head.whole}{whole ? ' ×' : ''}
        </button>
        {chips.map((z) => (
          <button key={z.id} type="button" className={z.level === 2 ? 'ep' : ''}
            aria-label={t.head.removeAria(zoneName(z.id))} onClick={() => onRemove(z.id)}>
            {zoneName(z.id)}
            {z.level === 2 ? ` · ${t.head.epicenter}` : ''} ×
          </button>
        ))}
        {!zones.length && <span className="hint">{t.head.none}</span>}
      </div>
      {side && (
        <div className="side">
          {t.head.side}{' '}
          <b>{t.head.sides[side]}</b>
          {(side === 'left' || side === 'right') && `, ${t.head.sides.oneSided}`}
        </div>
      )}
      <p className="hint" style={{ margin: '8px 0 0' }}>{t.head.hint}</p>
    </>
  );
}
