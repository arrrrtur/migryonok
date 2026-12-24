// Главная во время приступа: сила сейчас, замер, лекарства, «Прошло» и линия боли.
import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { api } from '../api/client';
import { invalidateDiary } from '../api/hooks';
import type { Attack, AttackPatch, Intake, Medication, Relief } from '../api/types';
import { AttackCurve } from '../components/AttackCurve';
import { EndSheet } from '../components/EndSheet';
import { Mascot } from '../components/Mascot';
import { PainSlider } from '../components/PainSlider';
import { PillIcon } from '../components/PillIcon';
import { PillSheet } from '../components/PillSheet';
import { Card } from '../components/ui';
import { t } from '../i18n/ru';
import { newClientId } from '../lib/id';
import { painMeds } from '../lib/meds';
import { painLabel, painVar } from '../lib/pain';
import { currentPain, isStale, lastMark } from '../lib/readings';
import { dayTime, formatDuration, hhmm, inTz, now, nowIn } from '../lib/time';
import { haptic } from '../telegram/init';

/** Через столько часов после приёма спрашиваем, помогло ли. */
const RELIEF_HOURS = 2;

const RELIEFS: Relief[] = ['full', 'partial', 'none'];

export function Live({ a, tz, meds, pill, onTook, notify }: {
  a: Attack;
  tz: string;
  meds: Medication[];
  /** Тигрёнок обнимает таблетку: приём только что записан. */
  pill: boolean;
  onTook: (m: Medication) => void;
  notify: (msg: string) => void;
}) {
  const nav = useNavigate();
  const [, tick] = useState(0);
  const [next, setNext] = useState<number | null>(null);
  const [sheet, setSheet] = useState<'pill' | 'end' | null>(null);
  const [busy, setBusy] = useState(false);
  const close = useCallback(() => setSheet(null), []);
  // Ключи живут до успеха: повтор после потерянного ответа не запишет второй замер или таблетку.
  const readingKey = useRef(newClientId());
  const takeKey = useRef(newClientId());

  useEffect(() => {
    const id = setInterval(() => tick((n) => n + 1), 60_000);
    return () => clearInterval(id);
  }, []);

  const pain = currentPain(a);
  const value = next ?? pain;
  const kit = painMeds(meds);
  const since = (iso: string) => now().diff(inTz(iso, 'utc'));

  /** Действие с сервером: одно за раз, при сбое — сообщение и можно повторить. */
  const act = async (fn: () => Promise<unknown>) => {
    if (busy) return;
    setBusy(true);
    try {
      await fn();
      haptic.success();
      setSheet(null);
      await invalidateDiary();
    } catch {
      haptic.error();
      notify(t.common.saveError);
    } finally {
      setBusy(false);
    }
  };

  const measure = (intensity: number) => act(async () => {
    await api.addReading(a.id, { intensity, client_id: readingKey.current });
    readingKey.current = newClientId();
    setNext(null);
    notify(t.live.written(intensity, hhmm(nowIn(tz))));
  });
  const take = (m: Medication) => act(async () => {
    await api.addIntake(a.id, { medication_id: m.id, client_id: takeKey.current });
    takeKey.current = newClientId();
    onTook(m);
  });
  const end = (p: AttackPatch) => act(() => api.updateAttack(a.id, p));

  const endSheet = sheet === 'end' && <EndSheet a={a} tz={tz} onClose={close} onEnd={end} />;
  const details = (
    <button type="button" className="btn ghost" onClick={() => nav(`/record/${a.id}`)}>{t.live.details}</button>
  );

  if (isStale(a)) {
    return (
      <Card className="stack">
        <div className="row">
          <div className="grow">
            <p className="hint">{t.live.since(dayTime(inTz(a.started_at, tz)))}</p>
            <h1 className="h-xl">{t.live.staleTitle}</h1>
          </div>
          <Mascot state="calm" className="ring" />
        </div>
        <p className="hint muted-p">{t.live.staleHint(dayTime(lastMark(a, tz)))}</p>
        <button type="button" className="btn" disabled={busy} onClick={() => setSheet('end')}>{t.live.over}</button>
        <button type="button" className="btn ghost" disabled={busy} onClick={() => void measure(pain)}>{t.live.still}</button>
        {details}
        {endSheet}
      </Card>
    );
  }

  const ask = a.intakes.find((i) =>
    !i.relief && kit.some((m) => m.id === i.medication_id) && since(i.taken_at).as('hours') >= RELIEF_HOURS);

  return (
    <>
      <Card className="live">
        <div className="grow">
          <p className="hint">{t.live.since(dayTime(inTz(a.started_at, tz)))}</p>
          <p className="live-now num">{pain}</p>
          <p className="live-word">{painLabel(pain)}</p>
          <p className="hint">{t.live.lasts(formatDuration(since(a.started_at).toMillis()))}</p>
        </div>
        <div className="ring face-ring" style={{ ['--face-bg' as string]: painVar(pill ? 0 : pain) }} aria-hidden="true">
          <Mascot state={pill ? 'pill' : 'calm'} pain={pill ? undefined : pain} />
        </div>
      </Card>

      {ask && (
        <Card>
          <p className="h">{t.live.askRelief(ask.medication_name)}</p>
          <p className="hint muted-p">{t.live.askReliefHint(formatDuration(since(ask.taken_at).toMillis()))}</p>
          <div className="row">
            {RELIEFS.map((r) => (
              <button key={r} type="button" className="btn ghost grow" disabled={busy}
                onClick={() => void act(() => api.updateIntake(ask.id, { relief: r }))}>
                {t.live.relief[r]}
              </button>
            ))}
          </div>
        </Card>
      )}

      <Card className="stack">
        <p className="h">{t.live.howNow}</p>
        <PainSlider value={value} onChange={setNext} ariaLabel={t.live.sliderAria} />
        <div className="ticks" aria-hidden="true">
          {[0, 2, 4, 6, 8, 10].map((n) => <span key={n}>{n}</span>)}
        </div>
        <button type="button" className="btn ghost" disabled={busy}
          onClick={() => (value === 0 ? setSheet('end') : void measure(value))}>
          {value === 0 ? t.live.over : t.live.write(value)}
        </button>
      </Card>

      <div className="pair live-actions">
        <button type="button" className="btn ghost" onClick={() => (kit.length ? setSheet('pill') : nav('/kit/new'))}>
          {t.live.tookPill}
        </button>
        <button type="button" className="btn ghost" onClick={() => nav(`/quiet/${a.id}`)}>{t.live.quiet}</button>
        <button type="button" className="btn wide" disabled={busy} onClick={() => setSheet('end')}>{t.live.over}</button>
      </div>

      <Card>
        <p className="h">{t.live.curveTitle}</p>
        <AttackCurve a={a} tz={tz} />
        {a.intakes.map((i) => (
          <Taken key={i.id} i={i} tz={tz} index={Math.max(0, kit.findIndex((m) => m.id === i.medication_id))} />
        ))}
        <div className="live-details">{details}</div>
      </Card>

      {sheet === 'pill' && <PillSheet a={a} tz={tz} meds={kit} onClose={close} onTaken={take} />}
      {endSheet}
    </>
  );
}

/** Принятая в приступе таблетка: когда, помогла ли или когда спросим. */
function Taken({ i, tz, index }: { i: Intake; tz: string; index: number }) {
  const at = inTz(i.taken_at, tz);
  const askAt = at.plus({ hours: RELIEF_HOURS });
  const hint = i.relief ? t.live.reliefDone[i.relief] : askAt > now() ? t.today.askAt(hhmm(askAt)) : null;
  return (
    <div className="taken">
      <PillIcon index={index} />
      <div className="grow">
        {t.today.takenLine(i.medication_name, i.dose, hhmm(at))}
        {hint && <div className="hint">{hint}</div>}
      </div>
    </div>
  );
}
