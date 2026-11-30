// Тигрёнок Мигрёнок. Интерфейс <Mascot state pain /> сохранится, когда SVG-заготовку
// заменит Rive-анимация.
import { useId } from 'react';
import { mascotSvg, type MascotState } from './mascotSvg';

export type { MascotState };

export interface MascotProps {
  state?: MascotState;
  /** 0–10: мордочка по шкале боли (таблица в разделе 5 ТЗ). */
  pain?: number;
  className?: string;
}

export function Mascot({ state = 'calm', pain, className = '' }: MascotProps) {
  const id = 'mz' + useId().replace(/[^a-zA-Z0-9]/g, '');
  const st = pain != null && state !== 'quiet' ? '' : state;
  return (
    <span
      className={`mascot ${className}`}
      dangerouslySetInnerHTML={{ __html: mascotSvg(st, pain, id) }}
    />
  );
}
