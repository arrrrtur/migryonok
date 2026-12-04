import type { Zone, ZoneId } from '../api/types';
import { t } from '../i18n/ru';
import { zoneName } from '../lib/zones';

// Плоская схема зон: вид спереди и сзади — фолбэк 3D-головы без WebGL. Спереди левая сторона
// пациента справа от зрителя, сзади — слева. Зоны не перекрываются: заливка полупрозрачная.

type Shape = { id: ZoneId; d: string };

// Голова: эллипс cx=75 cy=86 rx=58 ry=66 (чуть овальная); зоны обрезаются по эллипсу.
const HEAD = { cx: 75, cy: 86, rx: 58, ry: 66 };
const rect = (x: number, y: number, w: number, h: number) => `M${x} ${y}h${w}v${h}h${-w}Z`;
/** Отражение фигуры из прямоугольников по вертикальной оси головы. */
const mirror = (pts: [number, number][]) => pts.map(([x, y]) => [150 - x, y] as [number, number]);
const poly = (pts: [number, number][]) => `M${pts.map(([x, y]) => `${x} ${y}`).join('L')}Z`;

const FRONT: Shape[] = [
  { id: 'crown', d: rect(0, 0, 150, 40) },
  { id: 'fore_r', d: rect(30, 40, 33, 24) },
  { id: 'fore_c', d: rect(63, 40, 24, 24) },
  { id: 'fore_l', d: rect(87, 40, 33, 24) },
  { id: 'temple_r', d: rect(0, 40, 30, 56) },
  { id: 'temple_l', d: rect(120, 40, 30, 56) },
  { id: 'eye_r', d: rect(30, 64, 36, 32) },
  { id: 'bridge', d: rect(66, 64, 18, 32) },
  { id: 'eye_l', d: rect(84, 64, 36, 32) },
  { id: 'face_r', d: rect(0, 96, 75, 32) },
  { id: 'face_l', d: rect(75, 96, 75, 32) },
  { id: 'jaw_r', d: rect(0, 128, 75, 48) },
  { id: 'jaw_l', d: rect(75, 128, 75, 48) },
];

// Сзади: по бокам на уровне уха — «за ухом», теменная огибает её сверху.
const PAR_L: [number, number][] = [[0, 40], [75, 40], [75, 76], [40, 76], [40, 62], [0, 62]];
const BACK: Shape[] = [
  { id: 'crown', d: rect(0, 0, 150, 40) },
  { id: 'par_l', d: poly(PAR_L) },
  { id: 'par_r', d: poly(mirror(PAR_L)) },
  { id: 'behind_ear_l', d: rect(0, 62, 40, 50) },
  { id: 'behind_ear_r', d: rect(110, 62, 40, 50) },
  { id: 'occ_l', d: rect(40, 76, 35, 36) },
  { id: 'occ_r', d: rect(75, 76, 35, 36) },
  { id: 'neck_l', d: rect(0, 112, 75, 64) },
  { id: 'neck_r', d: rect(75, 112, 75, 64) },
];

// Шея сзади: под головой, верхний край идёт по контуру эллипса.
const NAPE: Shape[] = [
  { id: 'nape_l', d: 'M48 144A58 66 0 0 0 75 152V176H48Z' },
  { id: 'nape_r', d: 'M75 152A58 66 0 0 0 102 144V176H75Z' },
];

const EARS = {
  front: [{ id: 'ear_r' as ZoneId, cx: 15 }, { id: 'ear_l' as ZoneId, cx: 135 }],
  back: [15, 135],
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
  const zone = (s: Shape) => (
    <path key={s.id} d={s.d} className={cls(s.id)} role="button" tabIndex={0}
      aria-label={label(s.id)} aria-pressed={level(s.id) > 0}
      onClick={() => onTap(s.id)}
      onKeyDown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), onTap(s.id))} />
  );
  return (
    <figure className="head2d">
      <svg viewBox="0 0 150 176" role="group" aria-label={view === 'front' ? t.record.front : t.record.backView}>
        <defs>
          <clipPath id={clip}>
            <ellipse {...HEAD} />
          </clipPath>
        </defs>
        {view === 'back' && NAPE.map(zone)}
        <g clipPath={`url(#${clip})`}>{shapes.map(zone)}</g>
        <ellipse {...HEAD} className="head-outline" />
        {view === 'front'
          ? EARS.front.map((e) => (
            <ellipse key={e.id} cx={e.cx} cy="96" rx="9" ry="16" className={cls(e.id)} role="button" tabIndex={0}
              aria-label={label(e.id)} aria-pressed={level(e.id) > 0} onClick={() => onTap(e.id)}
              onKeyDown={(ev) => (ev.key === 'Enter' || ev.key === ' ') && (ev.preventDefault(), onTap(e.id))} />
          ))
          : EARS.back.map((cx) => <ellipse key={cx} cx={cx} cy="96" rx="9" ry="16" className="head-ear" aria-hidden="true" />)}
        {view === 'front' && (
          <g className="head-face" aria-hidden="true">
            <circle cx="56" cy="80" r="4" />
            <circle cx="94" cy="80" r="4" />
            <path d="M66 112 Q70.5 117 75 112 Q79.5 117 84 112" />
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

/** Миниатюра без WebGL: одна сторона схемы, без касаний и фокуса. */
export function HeadZones2DMini({ zones, side }: { zones: Zone[]; side: 'front' | 'back' }) {
  return (
    <div className="head2d-wrap mini" aria-hidden="true" inert>
      <View view={side} zones={zones} onTap={() => {}} />
    </div>
  );
}
