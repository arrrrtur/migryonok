// Линия боли за приступ: замеры точками, приёмы лекарств — пунктиром.
import type { Attack } from '../api/types';
import { t } from '../i18n/ru';
import { hhmm, inTz, now } from '../lib/time';

const W = 340;
const H = 136;
const LEFT = 8;
const RIGHT = W - 30;
const TOP = 12;
const BOTTOM = 104;

export function AttackCurve({ a, tz }: { a: Attack; tz: string }) {
  const start = inTz(a.started_at, tz);
  const end = a.end_unknown ? inTz(a.readings.at(-1)?.at ?? a.started_at, tz) : a.ended_at ? inTz(a.ended_at, tz) : now().setZone(tz);
  const span = Math.max(end.diff(start).toMillis(), 30 * 60_000); // короткий приступ не растягиваем на всю ширину
  const x = (iso: string) => LEFT + Math.min(1, Math.max(0, inTz(iso, tz).diff(start).toMillis() / span)) * (RIGHT - LEFT);
  const y = (v: number) => BOTTOM - (v / 10) * (BOTTOM - TOP);
  const last = a.readings.at(-1);
  const points = [...a.readings, ...(last && !a.end_unknown ? [{ at: end.toUTC().toISO()!, intensity: last.intensity }] : [])];
  const label = (dt: typeof start) => (start.hasSame(end, 'day') ? hhmm(dt) : `${dt.day} ${t.monthsShort[dt.month - 1]}. ${hhmm(dt)}`);
  return (
    <>
      <svg className="curve" viewBox={`0 0 ${W} ${H}`} role="img"
        aria-label={t.live.curve(a.readings.map((r) => `${label(inTz(r.at, tz))} — ${r.intensity}`).join(', '))}>
        {[0, 5, 10].map((v) => (
          <g key={v}>
            <path className="grid" d={`M${LEFT} ${y(v)}H${RIGHT}`} />
            <text x={W - 20} y={y(v) + 5}>{v}</text>
          </g>
        ))}
        {a.intakes.map((i) => (
          <path key={i.id} className="dose" d={`M${x(i.taken_at)} ${TOP}V${BOTTOM}`}>
            <title>{t.today.takenLine(i.medication_name, i.dose, hhmm(inTz(i.taken_at, tz)))}</title>
          </path>
        ))}
        <polyline points={points.map((p) => `${x(p.at)},${y(p.intensity)}`).join(' ')} />
        {a.readings.map((r) => (
          <circle key={r.at} cx={x(r.at)} cy={y(r.intensity)} r="5">
            <title>{`${label(inTz(r.at, tz))} — ${r.intensity}`}</title>
          </circle>
        ))}
        <text x={LEFT} y={H - 8}>{label(start)}</text>
        <text x={RIGHT} y={H - 8} textAnchor="end">{a.ended_at || a.end_unknown ? label(end) : t.live.nowMark}</text>
      </svg>
      {a.intakes.length > 0 && <p className="hint curve-key">{t.live.doseKey}</p>}
    </>
  );
}
