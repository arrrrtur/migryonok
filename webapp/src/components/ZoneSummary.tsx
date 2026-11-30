import type { Zone, ZoneId } from '../api/types';
import { t } from '../i18n/ru';
import { sideOf, sortZones, zoneName } from '../lib/zones';

/** Чипы выбранных зон (× снимает) и строка «Сторона: …» под головой. */
export function ZoneSummary({ zones, onRemove }: { zones: Zone[]; onRemove: (id: ZoneId) => void }) {
  const side = sideOf(zones);
  return (
    <>
      <div className="zl3">
        {zones.length ? (
          sortZones(zones).map((z) => (
            <button key={z.id} type="button" className={z.level === 2 ? 'ep' : ''}
              aria-label={t.head.removeAria(zoneName(z.id))} onClick={() => onRemove(z.id)}>
              {zoneName(z.id)}
              {z.level === 2 ? ` · ${t.head.epicenter}` : ''} ×
            </button>
          ))
        ) : (
          <span className="hint">{t.head.none}</span>
        )}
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
