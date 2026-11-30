// Тигрёнок Мигрёнок. Слои — mascot.svg (собирается из design/mascot), анимация — mascotRig.ts.
// TODO(mascot): заменить движок на Rive с тем же интерфейсом <Mascot state pain />.
import { useEffect, useId, useMemo, useRef } from 'react';
import { t } from '../i18n/ru';
import svgRaw from './mascot.svg?raw';
import { MascotRig, resolveMode, type MascotState } from './mascotRig';

export type { MascotState };

export interface MascotProps {
  /** calm — нет боли, happy — радуется, hurt — сильная боль, quiet — тихий режим (без анимации),
   *  pill — выпил таблетку, sleep — спит. */
  state?: MascotState;
  /** 0–10: сила боли по шкале. Важнее state, кроме pill, sleep и happy. */
  pain?: number;
  /** Не анимировать (тихий режим и prefers-reduced-motion выключают анимацию сами). */
  still?: boolean;
  className?: string;
}

/** У каждого экземпляра свои id слоёв, чтобы clipPath не пересекались. */
function withPrefix(svg: string, prefix: string) {
  return svg
    .replace(/ id="([^"]+)"/g, ` id="${prefix}$1"`)
    .replace(/url\(#([^)]+)\)/g, `url(#${prefix}$1)`);
}

export function Mascot({ state = 'calm', pain, still = false, className = '' }: MascotProps) {
  const prefix = 'mz' + useId().replace(/[^a-zA-Z0-9]/g, '') + '-';
  const html = useMemo(() => withPrefix(svgRaw, prefix), [prefix]);
  const box = useRef<HTMLSpanElement>(null);
  const rig = useRef<MascotRig | null>(null);
  const isStill = (el: Element) => still || state === 'quiet' || !!el.closest('.no-motion');
  const props = useRef({ state, pain, isStill });
  useEffect(() => {
    props.current = { state, pain, isStill };
  });

  useEffect(() => {
    const svg = box.current?.querySelector('svg');
    if (!svg) return;
    svg.setAttribute('aria-label', t.mascot.aria);
    const p = props.current;
    const r = new MascotRig(svg, prefix, resolveMode(p.state, p.pain), p.isStill(svg));
    rig.current = r;
    return () => {
      r.destroy();
      rig.current = null;
    };
  }, [prefix]);

  useEffect(() => {
    const svg = box.current?.querySelector('svg');
    if (rig.current && svg) rig.current.set(resolveMode(state, pain), props.current.isStill(svg));
  }, [state, pain, still]);

  return <span ref={box} className={`mascot ${className}`} dangerouslySetInnerHTML={{ __html: html }} />;
}
