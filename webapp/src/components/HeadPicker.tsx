import { Component, lazy, Suspense, useMemo, type ReactNode } from 'react';
import type { Zone, ZoneId } from '../api/types';
import { HeadZones2D } from './HeadZones2D';

// three.js и r3f — отдельный чанк, грузится только здесь.
const Head3D = lazy(() => import('./Head3D'));

function hasWebGL(): boolean {
  try {
    const c = document.createElement('canvas');
    return !!(c.getContext('webgl2') || c.getContext('webgl'));
  } catch {
    return false;
  }
}

/** Если 3D-модуль упал (нет памяти, ошибка шейдера), показываем плоскую схему. */
class Fallback extends Component<{ fallback: ReactNode; children: ReactNode }, { failed: boolean }> {
  state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  render() {
    return this.state.failed ? this.props.fallback : this.props.children;
  }
}

/** 3D-голова при наличии WebGL, иначе плоская схема с теми же 19 зонами. */
export function HeadPicker({ zones, onTap, flat }: { zones: Zone[]; onTap: (id: ZoneId) => void; flat?: boolean }) {
  const webgl = useMemo(() => !flat && hasWebGL(), [flat]);
  const flatView = <HeadZones2D zones={zones} onTap={onTap} />;
  if (!webgl) return flatView;
  return (
    <Fallback fallback={flatView}>
      <Suspense fallback={<div className="h3c skeleton" aria-busy="true" />}>
        <Head3D zones={zones} onTap={onTap} />
      </Suspense>
    </Fallback>
  );
}
