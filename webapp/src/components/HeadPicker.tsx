import { Component, lazy, Suspense, useCallback, useMemo, useState, type ReactNode } from 'react';
import type { Zone, ZoneId } from '../api/types';
import { miniView } from '../lib/zones';
import { HeadZones2D, HeadZones2DMini } from './HeadZones2D';

// three.js и r3f — отдельный чанк, грузится только здесь.
const Head3D = lazy(() => import('./Head3D'));
const Head3DMini = lazy(() => import('./Head3D').then((m) => ({ default: m.Head3DMini })));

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

/** 3D-голова; если она не запустилась, плоская схема с теми же зонами. */
export function HeadPicker({ zones, onTap, flat }: { zones: Zone[]; onTap: (id: ZoneId) => void; flat?: boolean }) {
  const webgl = useMemo(() => !flat && hasWebGL(), [flat]);
  const [failed, setFailed] = useState(false);
  const fail = useCallback(() => setFailed(true), []);
  const flatView = <HeadZones2D zones={zones} onTap={onTap} />;
  if (!webgl || failed) return flatView;
  return (
    <Fallback fallback={flatView}>
      <Suspense fallback={<div className="h3c skeleton" aria-busy="true" />}>
        <Head3D zones={zones} onTap={onTap} onFail={fail} />
      </Suspense>
    </Fallback>
  );
}

/** Миниатюра головы с отмеченными зонами для свёрнутого «Где болит»: без вращения и касаний. */
export function HeadMini({ zones, flat }: { zones: Zone[]; flat?: boolean }) {
  const webgl = useMemo(() => !flat && hasWebGL(), [flat]);
  const [failed, setFailed] = useState(false);
  const fail = useCallback(() => setFailed(true), []);
  const side = miniView(zones);
  const flatView = <HeadZones2DMini zones={zones} side={side} />;
  if (!webgl || failed) return flatView;
  return (
    <Fallback fallback={flatView}>
      <Suspense fallback={<div className="h3c mini skeleton" aria-busy="true" />}>
        <Head3DMini key={side} zones={zones} side={side} onFail={fail} />
      </Suspense>
    </Fallback>
  );
}
