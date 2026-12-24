import { useCallback, useState } from 'react';
import { useNavigate } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import { keys, useMe, useMedications, useToday } from '../api/hooks';
import { useTakeMed } from '../api/useTakeMed';
import type { MedReminder, Medication } from '../api/types';
import { PillGauge } from '../components/PillGauge';
import { PillIcon } from '../components/PillIcon';
import { Sheet } from '../components/Sheet';
import { Card, EmptyState, Label, Query, Toggle } from '../components/ui';
import { useToast } from '../components/useToast';
import { t } from '../i18n/ru';
import { dayMonth } from '../lib/time';

function MedRow({ m, i, onTake }: { m: Medication; i: number; onTake?: () => Promise<unknown> }) {
  const nav = useNavigate();
  const [busy, setBusy] = useState(false);
  const limit = m.monthly_limit_days;
  return (
    <div className="med">
      <PillIcon index={i} />
      <button type="button" className="grow linkbtn medname" onClick={() => nav(`/kit/${m.id}`)}>
        {[m.name, m.dose].filter(Boolean).join(' ')}
        <div className="hint">
          {[t.kit.kinds[m.kind], limit != null && t.kit.daysOf(m.days_this_month, limit)].filter(Boolean).join(', ')}
        </div>
      </button>
      {onTake && (
        <button type="button" className="chip" aria-label={t.kit.takeAria(m.name)} disabled={busy} onClick={async () => {
          setBusy(true);
          await onTake();
          setBusy(false);
        }}>
          {t.kit.take}
        </button>
      )}
    </div>
  );
}

/** «ежедневно, 09:00» или «раз в 28 дней · следующий 10 декабря». */
function schedule(rem: MedReminder): string | null {
  if (rem.interval_days) {
    return [t.kit.every(rem.interval_days), rem.next_dose_on ? t.kit.nextDose(dayMonth(rem.next_dose_on)) : null]
      .filter(Boolean).join(' · ');
  }
  return rem.enabled ? t.kit.daily(rem.local_time) : null;
}

function PreventiveRow({ m, i }: { m: Medication; i: number }) {
  const nav = useNavigate();
  const qc = useQueryClient();
  const rem = m.reminder ?? { enabled: false, local_time: '09:00' };
  return (
    <div className="med">
      <PillIcon index={i + 3} round />
      <button type="button" className="grow linkbtn medname"
        onClick={() => nav(`/kit/${m.id}`)}>
        {m.name}
        <div className="hint">{[m.dose, schedule(rem)].filter(Boolean).join(' · ')}</div>
      </button>
      <Toggle on={rem.enabled} label={t.kit.remind} onChange={async (enabled) => {
        // Только включение: режим и даты «раз в N дней» backend сохраняет.
        await api.setMedicationReminder(m.id, { enabled, local_time: rem.local_time });
        await qc.invalidateQueries({ queryKey: keys.medications });
      }} />
    </div>
  );
}

export function Kit() {
  const nav = useNavigate();
  const q = useMedications();
  const me = useMe().data;
  const today = useToday().data;
  const [toast, showToast] = useToast();
  const take = useTakeMed(showToast);
  const [why, setWhy] = useState(false);
  const closeWhy = useCallback(() => setWhy(false), []);

  return (
    <main className="screen with-tabs">
      <h1 className="h-xl">{t.kit.title}</h1>
      {me && today && <PillGauge d={today.pill_days} tz={me.tz} label={t.gauge.why} onClick={() => setWhy(true)} />}
      <Query q={q}>
        {(list) => {
          const active = list.filter((m) => !m.archived);
          const pain = active.filter((m) => m.kind !== 'preventive');
          const prev = active.filter((m) => m.kind === 'preventive');
          const archived = list.filter((m) => m.archived);
          return (
            <>
              <Label>{t.kit.mine}</Label>
              {pain.length ? (
                <Card>
                  {pain.map((m, i) => (
                    <MedRow key={m.id} m={m} i={i} onTake={() => take(m, today?.active_attack?.id ?? null)} />
                  ))}
                </Card>
              ) : (
                <EmptyState text={t.kit.empty} />
              )}
              <button type="button" className="btn ghost loose" onClick={() => nav('/kit/new')}>{t.kit.add}</button>
              <Label>{t.kit.preventive}</Label>
              <Card>
                {prev.length ? prev.map((m, i) => <PreventiveRow key={m.id} m={m} i={i} />) : (
                  <p className="hint" style={{ margin: 0 }}>{t.kit.preventiveEmpty}</p>
                )}
              </Card>
              <p className="hint" style={{ margin: 4 }}>{t.kit.hint}</p>
              {archived.length > 0 && (
                <>
                  <Label>{t.kit.archived}</Label>
                  <Card>{archived.map((m, i) => <MedRow key={m.id} m={m} i={i} />)}</Card>
                </>
              )}
            </>
          );
        }}
      </Query>
      {why && (
        <Sheet title={t.gauge.why} onClose={closeWhy}>
          {t.gauge.whyText.map((p) => <p key={p}>{p}</p>)}
          <button type="button" className="btn" onClick={closeWhy}>{t.gauge.ok}</button>
        </Sheet>
      )}
      {toast}
    </main>
  );
}
