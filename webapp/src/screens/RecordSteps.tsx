// Новая запись в три шага: сила и начало, место, лекарство. Сохранить можно с любого шага, остальное
// дополняется в сохранённой записи (Record).
import { useEffect, useReducer, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { DateTime } from 'luxon';
import { api } from '../api/client';
import { invalidateDiary } from '../api/hooks';
import type { Attack, DurationBucket, Medication, ZoneId } from '../api/types';
import { HeadPicker } from '../components/HeadPicker';
import { MedRows } from '../components/MedRows';
import { PainScale } from '../components/PainScale';
import { Card, SingleChips } from '../components/ui';
import { useToast } from '../components/useToast';
import { ZoneSummary } from '../components/ZoneSummary';
import { t } from '../i18n/ru';
import { flatHead } from '../lib/flatHead';
import { painMeds } from '../lib/meds';
import { enqueue, isRetryable } from '../lib/outbox';
import { parkForm } from '../lib/parkedForm';
import { bodyOf, intakeInput, nowLocalInput, shiftLocal, timeFields, type FormState } from '../lib/recordForm';
import { now as nowUtc } from '../lib/time';
import { useDraftAutosave } from '../lib/useDraftAutosave';
import { cycleZone, toggleWhole } from '../lib/zones';
import { useBackButton, useMainButton } from '../telegram/buttons';
import { haptic, setVerticalSwipe } from '../telegram/init';

const STEPS = ['pain', 'where', 'meds'] as const;
type Step = (typeof STEPS)[number];

/** Чип времени начала → сколько часов назад. */
const AGO = { now: 0, hour: 1, three: 3 } as const;
type When = keyof typeof AGO | 'own';

const PAST_BUCKETS: DurationBucket[] = ['lt1h', '1to4h', '4to72h', 'all_day'];

type Action = Partial<FormState> | ((s: FormState) => Partial<FormState>);
const reducer = (s: FormState, a: Action): FormState => ({ ...s, ...(typeof a === 'function' ? a(s) : a) });

export function RecordSteps({ tz, meds, last, form, clientId, start }: {
  tz: string; meds: Medication[]; last: Attack | null; form: FormState; clientId: string;
  /** Шаг, с которого открыть: после «Добавить лекарство» — сразу аптечка. */
  start: Step;
}) {
  const nav = useNavigate();
  const [toast, showToast] = useToast();
  const [s, set] = useReducer(reducer, form);
  const [step, setStep] = useState<Step>(start);
  const [saving, setSaving] = useState(false);
  const finishDraft = useDraftAutosave(clientId, s);
  // «Сейчас» — момент, когда открыли запись, а не когда её дописали.
  const [opened] = useState(() => nowLocalInput(tz));
  const [when, setWhen] = useState<When>(form.start === opened ? 'now' : 'own');
  const title = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    setVerticalSwipe(false); // ползунок и голова не должны закрывать приложение свайпом
    return () => setVerticalSwipe(true);
  }, []);

  const past = s.bucket !== 'ongoing';
  const nowInput = nowLocalInput(tz);
  const future = s.start > nowInput;
  const startDt = DateTime.fromISO(s.start, { zone: tz });
  const index = STEPS.indexOf(step);

  const go = (to: Step) => {
    setStep(to);
    window.scrollTo(0, 0);
    title.current?.focus({ preventScroll: true });
  };

  const save = async (more = false) => {
    if (saving || future) return;
    setSaving(true);
    const input = {
      ...bodyOf(s), ...timeFields(s, tz), client_id: clientId, intakes: s.meds.map((l) => intakeInput(l, tz)),
    };
    try {
      const a = await api.createAttack(input);
      finishDraft();
      await invalidateDiary();
      haptic.success();
      if (more) nav(`/record/${a.id}`, { replace: true });
      else nav(-1);
    } catch (e) {
      if (isRetryable(e)) {
        // Нет сети: запись остаётся на телефоне и уйдёт сама, главная покажет «Нет сети».
        enqueue(input);
        finishDraft();
        haptic.success();
        nav(-1);
        return;
      }
      haptic.error();
      showToast(t.common.saveError);
      setSaving(false);
    }
  };

  const next = step === 'pain' ? 'where' : 'meds';
  const mainText = step === 'pain' ? t.record.steps.next
    : step === 'where' ? (s.zones.length ? t.record.steps.next : t.record.steps.skipWhere)
      : s.meds.length ? t.record.steps.save : t.record.steps.skipMeds;
  useMainButton({
    text: mainText, enabled: !future, loading: saving, onClick: () => (step === 'meds' ? void save() : go(next)),
  });
  useBackButton(() => (index > 0 ? go(STEPS[index - 1]) : nav(-1)));

  const pick = (w: When) => {
    setWhen(w);
    if (w !== 'own') set({ start: shiftLocal(opened, AGO[w]) });
  };

  const heading = {
    pain: past ? t.record.steps.painPast(`${startDt.day} ${t.monthsGen[startDt.month - 1]}`) : t.record.steps.pain,
    where: past ? t.record.steps.wherePast : t.record.steps.where,
    meds: past ? t.record.steps.medsPast : t.record.steps.meds,
  }[step];
  const kit = painMeds(meds);

  return (
    <main className="screen with-main">
      <div className="steps">
        <div className="bars" role="img" aria-label={t.record.steps.progress(index + 1)}>
          {STEPS.map((x, i) => <i key={x} className={i <= index ? 'on' : ''} />)}
        </div>
        {step !== 'meds' && (
          <button type="button" className="linkbtn" disabled={saving || future} onClick={() => void save()}>
            {t.record.steps.save}
          </button>
        )}
      </div>
      <h1 ref={title} tabIndex={-1} className="h-xl step-title">{heading}</h1>

      {step === 'pain' && (
        <>
          <PainScale value={s.intensity} onChange={(intensity) => set({ intensity })} />
          <Card>
            <p className="h">{t.record.steps.when}</p>
            {!past && (
              <div className="step-when">
                <SingleChips<When> ariaLabel={t.record.steps.when} allowEmpty={false} value={when} onChange={(w) => w && pick(w)}
                  options={[
                    { value: 'now', label: t.record.steps.now },
                    { value: 'hour', label: t.record.steps.hourAgo },
                    { value: 'three', label: t.record.steps.threeAgo },
                    { value: 'own', label: t.record.steps.own },
                  ]} />
              </div>
            )}
            {(past || when === 'own') && (
              <div className="inp">
                <label htmlFor="step-start">{t.record.steps.startAt}</label>
                <input id="step-start" type="datetime-local" value={s.start} max={nowInput} aria-invalid={future}
                  aria-describedby={future ? 'step-start-error' : undefined}
                  onChange={(e) => e.target.value && set({ start: e.target.value })} />
              </div>
            )}
            {future && <p id="step-start-error" className="field-error" role="alert">{t.record.endInFuture}</p>}
            {past && (
              <div className="step-when">
                <SingleChips ariaLabel={t.record.duration} allowEmpty={false} value={s.bucket}
                  onChange={(b) => b && set({ bucket: b, end: null })}
                  options={PAST_BUCKETS.map((v) => ({ value: v, label: t.record.durations[v] }))} />
              </div>
            )}
          </Card>
        </>
      )}

      {step === 'where' && (
        <>
          <Card className="h3">
            <HeadPicker zones={s.zones} flat={flatHead} onTap={(id: ZoneId) => {
              haptic.selection();
              set((st) => ({ zones: cycleZone(st.zones, id) }));
            }} />
            <ZoneSummary zones={s.zones}
              onRemove={(id) => set((st) => ({ zones: st.zones.filter((z) => z.id !== id) }))}
              onWhole={() => {
                haptic.selection();
                set((st) => ({ zones: toggleWhole(st.zones) }));
              }} />
          </Card>
          {last && (
            <button type="button" className="btn ghost" onClick={() => {
              haptic.selection();
              set({ zones: last.zones, side: last.side_pattern, character: last.character, triggers: last.trigger_ids });
            }}>
              {t.record.asLastTime}
            </button>
          )}
        </>
      )}

      {step === 'meds' && (
        <>
          <Card>
            <p className="hint muted-p">{past ? t.record.steps.medsHintPast : t.record.steps.medsHint}</p>
            {kit.length === 0 && <p>{t.record.noMeds}</p>}
            {kit.map((m, i) => (
              <MedRows key={m.id} med={m} index={i} nowLocal={nowInput} at={past ? s.start : nowInput}
                sameDay={startDt.hasSame(nowUtc().setZone(tz), 'day')} lines={s.meds.filter((l) => l.med === m.id)}
                onChange={(lines) => set((st) => ({ meds: [...st.meds.filter((l) => l.med !== m.id), ...lines] }))} />
            ))}
            <button type="button" className="btn link" onClick={() => {
              parkForm({ attackId: null, clientId, form: s });
              nav('/kit/new');
            }}>
              {t.record.addMed}
            </button>
          </Card>
          <button type="button" className="btn ghost" disabled={saving} onClick={() => void save(true)}>
            {t.record.steps.saveMore}
          </button>
        </>
      )}
      {toast}
    </main>
  );
}
