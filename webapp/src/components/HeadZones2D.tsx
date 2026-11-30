import type { Zone, ZoneId } from '../api/types';
import { t } from '../i18n/ru';
import { zoneName } from '../lib/zones';

// Плоская схема 19 зон: вид спереди и сзади. Это и первый вариант экрана записи, и фолбэк
// 3D-головы без WebGL. Спереди левая сторона пациента справа от зрителя, сзади — слева.

type Shape = { id: ZoneId; d: string };

// Голова: эллипс cx=75 cy=88 rx=56 ry=70; зоны — прямоугольники, обрезанные по эллипсу.
const rect = (x: number, y: number, w: number, h: number) => `M${x} ${y}h${w}v${h}h${-w}Z`;

const FRONT: Shape[] = [
  { id: 'crown', d: rect(0, 0, 150, 34) },
  { id: 'fore_r', d: rect(30, 34, 33, 30) },
  { id: 'fore_c', d: rect(63, 34, 24, 30) },
  { id: 'fore_l', d: rect(87, 34, 33, 30) },
  { id: 'temple_r', d: rect(0, 34, 30, 64) },
  { id: 'temple_l', d: rect(120, 34, 30, 64) },
  { id: 'eye_r', d: rect(30, 64, 36, 34) },
  { id: 'bridge', d: rect(66, 64, 18, 34) },
  { id: 'eye_l', d: rect(84, 64, 36, 34) },
  { id: 'face_r', d: rect(0, 98, 75, 72) },
  { id: 'face_l', d: rect(75, 98, 75, 72) },
];

const BACK: Shape[] = [
  { id: 'crown', d: rect(0, 0, 150, 34) },
  { id: 'par_l', d: rect(0, 34, 75, 44) },
  { id: 'par_r', d: rect(75, 34, 75, 44) },
  { id: 'occ_l', d: rect(0, 78, 75, 44) },
  { id: 'occ_r', d: rect(75, 78, 75, 44) },
  { id: 'neck_l', d: rect(0, 122, 75, 48) },
  { id: 'neck_r', d: rect(75, 122, 75, 48) },
];

const EARS = {
  front: [{ id: 'ear_r' as ZoneId, cx: 16 }, { id: 'ear_l' as ZoneId, cx: 134 }],
  back: [{ id: 'ear_l' as ZoneId, cx: 16 }, { id: 'ear_r' as ZoneId, cx: 134 }],
};

function View({ view, zones, onTap }: { view: 'front' | 'back'; zones: Zone[]; onTap: (id: ZoneId) => void }) {
  const level = (id: ZoneId) => zones.find((z) => z.id === id)?.level ?? 0;
  const cls = (id: ZoneId) => `zone ${['', 'on', 'ep'][level(id)]}`;
  const clip = `head-clip-${view}`;
  const shapes = view === 'front' ? FRONT : BACK;
  const label = (id: ZoneId) => {
    const l = level(id);
    return `${zoneName(id)}${l ? ', ' + t.head.levels[l] : ''}`;
  };
  return (
    <figure className="head2d">
      <svg viewBox="0 0 150 170" role="group" aria-label={view === 'front' ? t.record.front : t.record.backView}>
        <defs>
          <clipPath id={clip}>
            <ellipse cx="75" cy="88" rx="56" ry="70" />
          </clipPath>
        </defs>
        <g clipPath={`url(#${clip})`}>
          {shapes.map((s) => (
            <path key={s.id} d={s.d} className={cls(s.id)} role="button" tabIndex={0}
              aria-label={label(s.id)} aria-pressed={level(s.id) > 0}
              onClick={() => onTap(s.id)}
              onKeyDown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), onTap(s.id))} />
          ))}
        </g>
        <ellipse cx="75" cy="88" rx="56" ry="70" className="head-outline" />
        {EARS[view].map((e) => (
          <ellipse key={e.id} cx={e.cx} cy="92" rx="9" ry="16" className={cls(e.id)} role="button" tabIndex={0}
            aria-label={label(e.id)} aria-pressed={level(e.id) > 0} onClick={() => onTap(e.id)}
            onKeyDown={(ev) => (ev.key === 'Enter' || ev.key === ' ') && (ev.preventDefault(), onTap(e.id))} />
        ))}
        {view === 'front' && (
          <g className="head-face" aria-hidden="true">
            <circle cx="56" cy="80" r="3.5" />
            <circle cx="94" cy="80" r="3.5" />
            <path d="M64 124 Q75 130 86 124" />
          </g>
        )}
      </svg>
      <figcaption className="hint">{view === 'front' ? t.record.front : t.record.backView}</figcaption>
    </figure>
  );
}

export function HeadZones2D({ zones, onTap }: { zones: Zone[]; onTap: (id: ZoneId) => void }) {
  return (
    <div className="head2d-wrap">
      <View view="front" zones={zones} onTap={onTap} />
      <View view="back" zones={zones} onTap={onTap} />
    </div>
  );
}
