// «Когда прошёл приступ?»: приступ закрылся без конца, потому что его забыли закрыть.
import { useCallback, useState } from 'react';
import { api } from '../api/client';
import { invalidateDiary } from '../api/hooks';
import type { Attack, AttackPatch } from '../api/types';
import { t } from '../i18n/ru';
import { forgottenEnds } from '../lib/readings';
import { dayTime, hhmm, inTz } from '../lib/time';
import { haptic } from '../telegram/init';
import { EndSheet } from './EndSheet';
import { Card } from './ui';

export function Unfinished({ a, tz, onError }: { a: Attack; tz: string; onError: () => void }) {
  const [busy, setBusy] = useState(false);
  const [sheet, setSheet] = useState(false);
  const close = useCallback(() => setSheet(false), []);
  const { sameDay, nextDay } = forgottenEnds(a, tz);

  const save = async (p: AttackPatch) => {
    setBusy(true);
    try {
      await api.updateAttack(a.id, p);
      haptic.success();
      await invalidateDiary();
    } catch {
      onError();
    } finally {
      setBusy(false);
    }
  };
  const option = (label: string, at: typeof sameDay) => (
    <button type="button" className="btn ghost two-line" disabled={busy} onClick={() => void save({ ended_at: at.toUTC().toISO()! })}>
      {label}
      <span>{t.live.around(hhmm(at))}</span>
    </button>
  );

  return (
    <Card>
      <p className="h">{t.live.unfinishedTitle}</p>
      <p className="hint muted-p">{t.live.unfinishedHint(dayTime(inTz(a.started_at, tz)))}</p>
      <div className="pair">
        {option(t.live.sameDay, sameDay)}
        {nextDay && option(t.live.nextDay, nextDay)}
        <button type="button" className="btn ghost" disabled={busy} onClick={() => setSheet(true)}>{t.live.ownTime}</button>
        <button type="button" className="btn ghost" disabled={busy} onClick={() => void save({ end_dismissed: true })}>{t.live.forgot}</button>
      </div>
      {sheet && <EndSheet a={a} tz={tz} presets={false} initial={sameDay.toUTC().toISO()!} onClose={close} onEnd={save} />}
    </Card>
  );
}
