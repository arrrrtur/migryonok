import type { Medication } from '../api/types';
import { t } from '../i18n/ru';
import { newClientId } from '../lib/id';
import { withTime, type MedLine } from '../lib/recordForm';
import { haptic } from '../telegram/init';
import { PillIcon } from './PillIcon';

/** Лекарство из аптечки: по строке на каждый приём, «Ещё приём» добавляет следующую. */
export function MedRows({ med, lines, index, nowLocal, at = nowLocal, sameDay, onChange }: {
  med: Medication; lines: MedLine[]; index: number; nowLocal: string;
  /** Время нового приёма: сейчас, а в записи за прошлый день — начало приступа. */
  at?: string; sameDay: boolean; onChange: (l: MedLine[]) => void;
}) {
  const add = () => {
    haptic.selection();
    onChange([...lines, { key: newClientId(), med: med.id, qty: 1, at }]);
  };
  const setQty = (line: MedLine, qty: number) => {
    haptic.selection();
    onChange(qty > 0 ? lines.map((l) => (l.key === line.key ? { ...l, qty } : l)) : lines.filter((l) => l.key !== line.key));
  };
  const setAt = (line: MedLine, at: string) => onChange(lines.map((l) => (l.key === line.key ? { ...l, at } : l)));

  if (!lines.length) {
    return (
      <div className="med">
        <PillIcon index={index} />
        <div className="grow">
          {med.name}
          <div className="hint">{[med.dose, t.record.medFromKit].filter(Boolean).join(' · ')}</div>
        </div>
        <div className="step">
          <button type="button" aria-label={`${t.record.less}: ${med.name}`} disabled>−</button>
          <b className="num" aria-live="polite">0</b>
          <button type="button" aria-label={`${t.record.more}: ${med.name}`} onClick={add}>+</button>
        </div>
      </div>
    );
  }
  return (
    <>
      {lines.map((l, i) => {
        const name = t.record.intakeN(med.name, i + 1);
        // Приступ сегодняшний — хватит часов; в давней записи у приёма видна и дата.
        const timeOnly = sameDay && l.at.slice(0, 10) === nowLocal.slice(0, 10);
        return (
          <div key={l.key} className="med">
            <PillIcon index={index} />
            <div className="grow">
              {med.name}
              <div className="hint">
                {med.dose && `${med.dose} · `}
                {timeOnly ? (
                  <input type="time" className="inline-time" aria-label={`${t.record.takenAt}: ${name}`} value={l.at.slice(11)}
                    onChange={(e) => e.target.value && setAt(l, withTime(l.at, e.target.value, nowLocal))} />
                ) : (
                  <input type="datetime-local" className="inline-time" aria-label={`${t.record.takenAt}: ${name}`} value={l.at}
                    max={nowLocal} onChange={(e) => e.target.value && setAt(l, e.target.value > nowLocal ? nowLocal : e.target.value)} />
                )}
              </div>
            </div>
            <div className="step">
              <button type="button" aria-label={`${t.record.less}: ${name}`} onClick={() => setQty(l, l.qty - 1)}>−</button>
              <b className="num" aria-live="polite">{l.qty}</b>
              <button type="button" aria-label={`${t.record.more}: ${name}`} onClick={() => setQty(l, Math.min(20, l.qty + 1))}>+</button>
            </div>
          </div>
        );
      })}
      <button type="button" className="linkbtn again" aria-label={`${t.record.anotherIntake}: ${med.name}`} onClick={add}>
        {t.record.anotherIntake}
      </button>
    </>
  );
}
