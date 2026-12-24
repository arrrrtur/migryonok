// «Какую таблетку приняли?»: приём в одно касание — в идущий приступ или без приступа.
import { useState } from 'react';
import { useNavigate } from 'react-router';
import type { Attack, Medication } from '../api/types';
import { t } from '../i18n/ru';
import { hhmm, inTz, nowIn } from '../lib/time';
import { PillIcon } from './PillIcon';
import { Sheet } from './Sheet';

function lastTaken(m: Medication, a: Attack | null, tz: string) {
  const mine = (a?.intakes ?? []).filter((i) => i.medication_id === m.id).map((i) => hhmm(inTz(i.taken_at, tz)));
  if (mine.length) return t.today.takenToday(mine.join(', '));
  if (!m.last_taken_at) return null;
  const at = inTz(m.last_taken_at, tz);
  const today = nowIn(tz).startOf('day');
  if (at >= today) return t.today.takenToday(hhmm(at));
  if (at >= today.minus({ days: 1 })) return t.today.takenYesterday(hhmm(at));
  return t.today.takenOn(`${at.day} ${t.monthsShort[at.month - 1]}.`);
}

export function PillSheet({ a, tz, meds, onClose, onTaken }: {
  /** Приступ, в который пишем приём; null — без приступа. */
  a: Attack | null; tz: string; meds: Medication[]; onClose: () => void; onTaken: (m: Medication) => Promise<void>;
}) {
  const nav = useNavigate();
  const [busy, setBusy] = useState(false);
  const time = hhmm(nowIn(tz));
  return (
    <Sheet title={t.today.pillSheet} onClose={onClose}>
      <p className="hint sheet-hint">{a ? t.today.pillSheetHint(time) : t.today.pillSheetLoose(time)}</p>
      <div>
        {meds.map((m, i) => {
          const limit = m.monthly_limit_days;
          return (
            <button key={m.id} type="button" className="med" disabled={busy} onClick={async () => {
              setBusy(true);
              try {
                await onTaken(m);
              } finally {
                setBusy(false);
              }
            }}>
              <PillIcon index={i} />
              <div className="grow">
                {m.name}
                <div className="hint">{[m.dose, lastTaken(m, a, tz)].filter(Boolean).join(' · ')}</div>
              </div>
              {limit != null && <span className="hint num">{t.kit.daysOf(m.days_this_month, limit)}</span>}
              {limit != null && (
                <div className="usage" aria-hidden="true">
                  <i style={{ width: `${Math.min(100, (m.days_this_month / limit) * 100)}%`, background: `var(--mg-pill-${i % 5})` }} />
                </div>
              )}
            </button>
          );
        })}
      </div>
      <button type="button" className="btn link sheet-link" onClick={() => nav('/kit/new')}>{t.today.addToKit}</button>
      <button type="button" className="btn ghost" onClick={onClose}>{t.common.cancel}</button>
    </Sheet>
  );
}
