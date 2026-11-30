import { t } from '../i18n/ru';
import { painTextVar, painVar } from '../lib/pain';
import { Mascot } from './Mascot';
import { PainSlider } from './PainSlider';

/** Карточка шкалы из макета: маскот на круге цвета боли, крупная цифра, подпись, ползунок. */
export function PainScale({ value, onChange }: { value: number; onChange: (v: number) => void }) {
  return (
    <div className="card scale">
      <div className="face" style={{ ['--face-bg' as string]: painVar(value) }} aria-hidden="true">
        <Mascot pain={value} />
      </div>
      <div className="pv num" style={{ color: value ? painTextVar(value) : 'var(--mg-hint)' }} aria-hidden="true">
        {value}
      </div>
      <div className="pl" aria-live="polite">{t.pain.labels[value]}</div>
      <PainSlider value={value} onChange={onChange} />
      <div className="ticks" aria-hidden="true">
        {[0, 2, 4, 6, 8, 10].map((n) => <span key={n}>{n}</span>)}
      </div>
    </div>
  );
}
