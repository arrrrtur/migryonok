import { useCallback, useEffect, useMemo, useReducer, useRef, useState, type ReactNode } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router';
import { DateTime } from 'luxon';
import { ApiError, api } from '../api/client';
import { invalidateDiary, useAttack, useMe, useMedications, useToday, useTriggers } from '../api/hooks';
import type {
  Attack, AuraDuration, AuraTiming, AuraType, Character, DurationBucket, Impact, Medication, Radiate, SidePattern,
  Symptom, Trigger, Zone, ZoneId,
} from '../api/types';
import { AddChip } from '../components/AddChip';
import { HeadMini, HeadPicker } from '../components/HeadPicker';
import { AttackCurve } from '../components/AttackCurve';
import { Mascot } from '../components/Mascot';
import { PainScale } from '../components/PainScale';
import { PillIcon } from '../components/PillIcon';
import { Card, Label, MultiChips, Query, SingleChips, Toggle } from '../components/ui';
import { useToast } from '../components/useToast';
import { ZoneSummary } from '../components/ZoneSummary';
import { t } from '../i18n/ru';
import { deleteAttackWithUndo } from '../lib/deleteAttack';
import { clearDraft, currentDraft, draftSummary, saveDraft, type Draft } from '../lib/draft';
import { newClientId } from '../lib/id';
import { dropFromOutbox, enqueue, isRetryable, outboxItem } from '../lib/outbox';
import {
  bodyOf, emptyForm, endError, formOfAttack, formOfDraft, formOfInput, intakeChanges, intakeInput, nowLocalInput,
  timeFields, withTime, type FormState, type MedLine,
} from '../lib/recordForm';
import { hasRedFlag, RED_FLAGS } from '../lib/redFlags';
import { detailsSummary } from '../lib/recordSummary';
import { cycleZone, isWhole, sortZones, toggleWhole, zoneName } from '../lib/zones';
import { formatDuration, hhmm, now as nowUtc } from '../lib/time';
import { useBackButton, useMainButton } from '../telegram/buttons';
import { haptic, setVerticalSwipe } from '../telegram/init';

const SIDE: SidePattern[] = ['always_same', 'alternates', 'switched'];
const RADIATES: Radiate[] = ['eye', 'neck', 'teeth'];
const CHARACTERS: Character[] = ['pulsating', 'pressing', 'squeezing', 'stabbing', 'dull'];
const SYMPTOMS: Symptom[] = ['nausea', 'vomiting', 'photophobia', 'phonophobia', 'worse_on_activity', 'aura'];
const IMPACTS: Impact[] = ['normal', 'reduced', 'bedridden'];
const AURA_TYPES: AuraType[] = ['visual', 'sensory', 'speech'];
const AURA_DURATIONS: AuraDuration[] = ['lt5m', '5to60m', 'gt60m'];
const AURA_TIMINGS: AuraTiming[] = ['before', 'during', 'without'];
const BUCKETS: DurationBucket[] = ['lt1h', '1to4h', '4to72h', 'all_day', 'ongoing'];

type Action = Partial<FormState> | ((s: FormState) => Partial<FormState>);
const reducer = (s: FormState, a: Action): FormState => ({ ...s, ...(typeof a === 'function' ? a(s) : a) });

/** Форма, из которой ушли в «Добавить лекарство»: после возврата открывается та же. */
interface Parked { attackId: number | null; clientId: string; form: FormState }
let parked: Parked | null = null;

function Section({ label, children }: { label: string; children: ReactNode }) {
  return (
    <>
      <Label>{label}</Label>
      {children}
    </>
  );
}

/** Чипы выбранных зон в свёрнутом «Где болит»: только показ, эпицентр первым. */
function ZoneChips({ zones }: { zones: Zone[] }) {
  if (!zones.length) return <p className="hint zc-none">{t.head.none}</p>;
  const whole = isWhole(zones);
  const list = whole ? zones.filter((z) => z.level === 2) : sortZones(zones);
  return (
    <ul className="zchips" aria-label={t.record.where}>
      {whole && <li className="zc">{t.head.whole}</li>}
      {list.map((z) => (
        <li key={z.id} className={`zc${z.level === 2 ? ' ep' : ''}`}>
          {zoneName(z.id)}{z.level === 2 ? ` · ${t.head.epicenter}` : ''}
        </li>
      ))}
    </ul>
  );
}

function Timer({ start }: { start: DateTime }) {
  const [, tick] = useState(0);
  useEffect(() => {
    const id = setInterval(() => tick((x) => x + 1), 30_000);
    return () => clearInterval(id);
  }, []);
  return <b className="num">{formatDuration(nowUtc().diff(start).toMillis())}</b>;
}

/** Лекарство из аптечки: по строке на каждый приём, «Ещё приём» добавляет следующую. */
function MedRows({ med, lines, index, nowLocal, sameDay, onChange }: {
  med: Medication; lines: MedLine[]; index: number; nowLocal: string; sameDay: boolean; onChange: (l: MedLine[]) => void;
}) {
  const add = () => {
    haptic.selection();
    onChange([...lines, { key: newClientId(), med: med.id, qty: 1, at: nowLocal }]);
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

/** Задержка записи черновика после изменения формы. */
const DRAFT_DELAY_MS = 400;

/**
 * Черновик новой записи: пишется, когда форма отличается от начальной, с задержкой и сразу при
 * сворачивании приложения. finish() — запись сохранена или ушла в очередь, черновик не нужен.
 */
function useDraftAutosave(enabled: boolean, clientId: string, s: FormState) {
  const [initial] = useState(() => JSON.stringify(s));
  const done = useRef(false);
  const latest = useRef(s);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  // enabled и clientId у экземпляра формы не меняются: flush стабилен.
  const flush = useCallback(() => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
    if (!enabled || done.current) return;
    if (JSON.stringify(latest.current) !== initial) saveDraft(clientId, latest.current);
  }, [enabled, clientId, initial]);

  useEffect(() => {
    latest.current = s;
    if (!enabled || done.current || JSON.stringify(s) === initial) return;
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(flush, DRAFT_DELAY_MS);
  }, [enabled, s, initial, flush]);

  useEffect(() => {
    const onHide = () => {
      if (document.visibilityState === 'hidden') flush();
    };
    document.addEventListener('visibilitychange', onHide);
    window.addEventListener('pagehide', onHide);
    return () => {
      document.removeEventListener('visibilitychange', onHide);
      window.removeEventListener('pagehide', onHide);
      flush(); // ушли с экрана без сохранения — черновик остаётся
    };
  }, [flush]);

  return () => {
    done.current = true;
    if (timer.current) clearTimeout(timer.current);
    clearDraft();
  };
}

/** Откуда взялась форма: сохранённый приступ, черновик, отклонённая запись или пустая. */
interface Source {
  form: FormState;
  clientId: string;
  /** Запись из очереди, которую сервер не принял: черновик ей не нужен. */
  rejected?: boolean;
}

function Form({ tz, attack, meds, triggers, last, source }: {
  tz: string; attack: Attack | null; meds: Medication[]; triggers: Trigger[]; last: Attack | null; source: Source;
}) {
  const nav = useNavigate();
  const [toast, showToast] = useToast();
  const [s, set] = useReducer(reducer, source.form);
  const [clientId] = useState(source.clientId);
  // Приступ до правки: на сервер уходят только изменения времени и приёмов.
  const [saved] = useState(() => (attack ? { form: formOfAttack(attack, tz), attack } : undefined));
  const isNew = !attack && !source.rejected;
  const finishDraft = useDraftAutosave(isNew, clientId, s);
  const [extraTriggers, setExtraTriggers] = useState<Trigger[]>([]);
  const [showFlags, setShowFlags] = useState(() => s.symptoms.some((x) => (RED_FLAGS as readonly string[]).includes(x)));
  const [saving, setSaving] = useState(false);
  const [headOpen, setHeadOpen] = useState(false);
  // Отклонённая запись: время, которое нужно поправить, лежит в подробностях.
  const [moreOpen, setMoreOpen] = useState(!!source.rejected);

  useEffect(() => {
    setVerticalSwipe(false); // ползунок и схема не должны закрывать приложение свайпом
    return () => setVerticalSwipe(true);
  }, []);

  const startDt = useMemo(() => DateTime.fromISO(s.start, { zone: tz }), [s.start, tz]);
  const activeMeds = meds.filter((m) => !m.archived && (m.kind !== 'preventive' || s.meds.some((l) => l.med === m.id)));
  const allTriggers = [...triggers, ...extraTriggers.filter((x) => !triggers.some((y) => y.id === x.id))];
  const aura = s.symptoms.includes('aura');
  const redFlag = hasRedFlag({ symptoms: s.symptoms, auraTypes: s.auraTypes, auraDuration: s.auraDuration });

  const save = async (thenQuiet = false) => {
    setSaving(true);
    try {
      const body = { ...bodyOf(s), ...timeFields(s, tz, saved), ...(thenQuiet ? { quiet_mode_used: true } : {}) };
      let result: Attack;
      if (!saved) {
        const input = { ...body, client_id: clientId, intakes: s.meds.map((l) => intakeInput(l, tz)) };
        try {
          result = await api.createAttack(input);
        } catch (e) {
          if (!isRetryable(e)) throw e;
          // Нет сети: запись остаётся на телефоне и уйдёт сама, главная покажет «Нет сети».
          enqueue(input);
          if (isNew) finishDraft();
          haptic.success();
          nav(-1);
          return;
        }
        if (isNew) finishDraft();
        else dropFromOutbox(clientId);
      } else {
        result = await api.updateAttack(saved.attack.id, body);
        await syncIntakes(saved.attack.id, saved.form.meds, s.meds, tz);
      }
      await invalidateDiary();
      haptic.success();
      if (thenQuiet) nav(`/quiet/${result.id}`, { replace: true });
      else nav(-1);
    } catch (e) {
      haptic.error();
      showToast(e instanceof ApiError && e.status === 409 ? t.record.otherOngoing : t.common.saveError);
      setSaving(false);
    }
  };

  const nowInput = nowLocalInput(tz);
  const badEnd = endError(s, nowInput);

  useMainButton({ text: t.record.save, onClick: () => void save(), enabled: !badEnd, loading: saving });
  useBackButton(() => nav(-1));

  // Без подтверждения: на 5 секунд внизу «Приступ удалён · Отменить».
  const remove = () => {
    if (!attack) return;
    haptic.selection();
    deleteAttackWithUndo(attack.id);
    nav(-1);
  };

  const addTrigger = async (title: string) => {
    try {
      const tr = await api.createTrigger(title);
      setExtraTriggers((l) => [...l, tr]);
      set((st) => ({ triggers: st.triggers.includes(tr.id) ? st.triggers : [...st.triggers, tr.id] }));
    } catch {
      showToast(t.common.saveError);
    }
  };

  const addMed = () => {
    parked = { attackId: attack?.id ?? null, clientId, form: s };
    nav('/kit/new');
  };

  const nowLocal = nowUtc().setZone(tz);
  const when = startDt.hasSame(nowLocal, 'day')
    ? `${t.record.today}, ${hhmm(startDt)}`
    : `${startDt.day} ${t.monthsGen[startDt.month - 1]}, ${hhmm(startDt)}`;

  return (
    <main className="screen with-main">
      <p className="rec-title">{attack ? t.record.editTitle : t.record.titleAt(when)}</p>

      <PainScale value={s.intensity} onChange={(intensity) => set({ intensity })} />
      {attack && attack.readings.length > 1 && (
        <Card>
          <p className="h">{t.live.curveTitle}</p>
          <p className="hint muted-p">{t.live.peakHint}</p>
          <AttackCurve a={attack} tz={tz} />
        </Card>
      )}

      {!attack && last && (
        <button type="button" className="btn ghost" style={{ marginBottom: 'var(--mg-space-gap)' }}
          onClick={() => set({
            zones: last.zones, side: last.side_pattern, character: last.character, triggers: last.trigger_ids,
          })}>
          {t.record.asLastTime}
        </button>
      )}

      <Section label={t.record.meds}>
        <Card>
          {activeMeds.length === 0 && <p className="hint" style={{ margin: '0 0 8px' }}>{t.record.noMeds}</p>}
          {activeMeds.map((m, i) => (
            <MedRows key={m.id} med={m} index={i} nowLocal={nowInput} sameDay={startDt.hasSame(nowLocal, 'day')}
              lines={s.meds.filter((l) => l.med === m.id)}
              onChange={(lines) => set((st) => ({ meds: [...st.meds.filter((l) => l.med !== m.id), ...lines] }))} />
          ))}
          <button type="button" className="btn ghost" style={{ marginTop: 8 }} onClick={addMed}>
            {t.record.addMed}
          </button>
        </Card>
      </Section>

      <Section label={t.record.impact}>
        <SingleChips ariaLabel={t.record.impact} value={s.impact} onChange={(impact) => set({ impact })}
          options={IMPACTS.map((v) => ({ value: v, label: t.record.impacts[v] }))} />
        <p className="hint sub-hint">{t.record.impactHint}</p>
      </Section>

      <Section label={t.record.where}>
        {headOpen ? (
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
            <button type="button" className="linkbtn" onClick={() => setHeadOpen(false)}>{t.record.headDone}</button>
          </Card>
        ) : (
          <Card className="headrow">
            <HeadMini zones={s.zones} flat={flatHead} />
            <div className="grow">
              <ZoneChips zones={s.zones} />
              <button type="button" className="linkbtn" aria-expanded={false} onClick={() => setHeadOpen(true)}>
                {s.zones.length ? t.record.headEdit : t.record.headMark}
              </button>
            </div>
          </Card>
        )}
      </Section>

      <Section label={t.record.triggers}>
        <MultiChips ariaLabel={t.record.triggers} value={s.triggers} onChange={(tr) => set({ triggers: tr })}
          options={allTriggers.map((x) => ({ value: x.id, label: x.title }))}
          extra={<AddChip label={t.record.customTrigger} placeholder={t.record.customTriggerPrompt}
            onAdd={(v) => void addTrigger(v)} />} />
      </Section>

      <Section label={t.record.symptoms}>
        <MultiChips ariaLabel={t.record.symptoms} value={s.symptoms} onChange={(symptoms) => set({ symptoms })}
          options={SYMPTOMS.map((v) => ({ value: v, label: t.record.symptomList[v] }))} />
        <p className="hint sub-hint">{t.record.activityHint}</p>
        {aura && (
          <Card className="aura">
            <p className="aura-h">{t.record.aura.types}</p>
            <MultiChips ariaLabel={t.record.aura.types} value={s.auraTypes} onChange={(auraTypes) => set({ auraTypes })}
              options={AURA_TYPES.map((v) => ({ value: v, label: t.record.aura.typeList[v] }))} />
            <p className="aura-h">{t.record.aura.duration}</p>
            <SingleChips ariaLabel={t.record.aura.duration} value={s.auraDuration}
              onChange={(auraDuration) => set({ auraDuration })}
              options={AURA_DURATIONS.map((v) => ({ value: v, label: t.record.aura.durations[v] }))} />
            <p className="aura-h">{t.record.aura.timing}</p>
            <SingleChips ariaLabel={t.record.aura.timing} value={s.auraTiming}
              onChange={(auraTiming) => set({ auraTiming })}
              options={AURA_TIMINGS.map((v) => ({ value: v, label: t.record.aura.timings[v] }))} />
          </Card>
        )}
        {s.symptoms.includes('photophobia') && (
          <div className="notice">
            {t.record.quietOffer}
            <button type="button" className="btn ghost" disabled={saving} onClick={() => void save(true)}>
              {t.record.quietOfferButton}
            </button>
          </div>
        )}
        {showFlags ? (
          <div style={{ marginTop: 'var(--mg-space-chip-gap)' }}>
            <MultiChips ariaLabel={t.record.redFlagsToggle} value={s.symptoms}
              onChange={(symptoms) => set({ symptoms })}
              options={RED_FLAGS.map((v) => ({ value: v, label: t.record.redFlags[v] }))} />
          </div>
        ) : (
          <button type="button" className="linkbtn" onClick={() => setShowFlags(true)}>
            {t.record.redFlagsToggle}
          </button>
        )}
        {redFlag && <div className="notice" role="alert">{t.record.redFlagWarn}</div>}
      </Section>

      <button type="button" className="card row fold" aria-expanded={moreOpen} aria-controls="rec-more"
        onClick={() => setMoreOpen((o) => !o)}>
        <span className="grow">
          <b>{t.record.details}</b>
          <span className="hint">{detailsSummary(s)}</span>
        </span>
        <span className="chev" aria-hidden="true">›</span>
      </button>
      {moreOpen && (
        <div id="rec-more">
        <Section label={t.record.side}>
          <SingleChips ariaLabel={t.record.side} value={s.side} onChange={(side) => set({ side })}
            options={SIDE.map((v) => ({ value: v, label: t.record.sidePattern[v] }))} />
          <div style={{ marginTop: 'var(--mg-space-chip-gap)' }}>
            <MultiChips ariaLabel={t.record.side} value={s.radiates} onChange={(radiates) => set({ radiates })}
              options={RADIATES.map((v) => ({ value: v, label: t.record.radiates[v] }))} />
          </div>
        </Section>

        <Section label={t.record.character}>
          <MultiChips ariaLabel={t.record.character} value={s.character} onChange={(character) => set({ character })}
            options={CHARACTERS.map((v) => ({ value: v, label: t.record.characters[v] }))} />
        </Section>

        <Section label={t.record.duration}>
          <div style={{ marginBottom: 8 }}>
            <SingleChips ariaLabel={t.record.duration} allowEmpty={false} value={s.bucket}
              // Другой чип — другая длительность: прежний конец к нему не относится.
              onChange={(b) => b && b !== s.bucket && set({ bucket: b, end: null, stillHurts: true })}
              options={BUCKETS.map((v) => ({ value: v, label: t.record.durations[v] }))} />
          </div>
          <Card>
            {s.bucket === 'ongoing' ? (
              <>
                <div className="dur">
                  <div>
                    <small>{t.record.started}</small>
                    <input type="time" aria-label={t.record.startedAt} value={hhmm(startDt)}
                      onChange={(e) => {
                        if (!e.target.value) return;
                        const [h, m] = e.target.value.split(':').map(Number);
                        let d = startDt.set({ hour: h, minute: m });
                        if (d > nowLocal) d = d.minus({ days: 1 });
                        set({ start: d.toFormat("yyyy-MM-dd'T'HH:mm") });
                      }} />
                  </div>
                  <div><small>{t.record.lasts}</small><Timer start={startDt} /></div>
                </div>
                <div className="row" style={{ marginTop: 12 }}>
                  <span className="grow">{t.record.stillHurts}</span>
                  <Toggle on={s.stillHurts} label={t.record.stillHurts}
                    onChange={(stillHurts) => set({ stillHurts, end: stillHurts ? null : nowInput })} />
                </div>
                {s.stillHurts
                  ? <div className="hint" style={{ marginTop: 6 }}>{t.record.stillHint}</div>
                  : <EndField s={s} max={nowInput} error={badEnd} onChange={(end) => set({ end: end ?? nowInput })} />}
              </>
            ) : (
              <>
              <div className="inp">
                <label htmlFor="rec-start">{t.record.startedAt}</label>
                <input id="rec-start" type="datetime-local" value={s.start}
                  max={nowLocal.toFormat("yyyy-MM-dd'T'HH:mm")}
                  onChange={(e) => e.target.value && set({ start: e.target.value })} />
              </div>
              <EndField s={s} max={nowInput} error={badEnd} onChange={(end) => set({ end })} />
              </>
            )}
          </Card>
        </Section>

        <Section label={t.record.note}>
          <Card>
            <textarea className="field" aria-label={t.record.note} placeholder={t.record.notePlaceholder}
              maxLength={2000} value={s.note} onChange={(e) => set({ note: e.target.value })} />
          </Card>
        </Section>
        </div>
      )}

      {attack && (
        <button type="button" className="btn danger" onClick={remove}>{t.record.delete}</button>
      )}
      {toast}
    </main>
  );
}

/** «Закончился»: время конца, сколько длился приступ или почему такое время не подходит. */
function EndField({ s, max, error, onChange }: {
  s: FormState; max: string; error: ReturnType<typeof endError>; onChange: (end: string | null) => void;
}) {
  const lasted = s.end ? DateTime.fromISO(s.end).diff(DateTime.fromISO(s.start)).toMillis() : 0;
  return (
    <>
      <div className="inp">
        <label htmlFor="rec-end">{t.record.ended}</label>
        <input id="rec-end" type="datetime-local" value={s.end ?? ''} min={s.start} max={max}
          aria-describedby="rec-end-hint" aria-invalid={!!error} onChange={(e) => onChange(e.target.value || null)} />
      </div>
      <p id="rec-end-hint" className={error ? 'field-error' : 'hint'} role={error ? 'alert' : undefined} style={{ margin: '6px 0 0' }}>
        {error === 'before' ? t.record.endBeforeStart
          : error === 'future' ? t.record.endInFuture
            : s.end ? t.record.wasFor(formatDuration(lasted)) : t.record.endHint}
      </p>
    </>
  );
}

/** Приёмы при правке: новые — POST, изменённые — PATCH, убранные — DELETE. Повтор после сбоя безопасен. */
async function syncIntakes(attackId: number, was: MedLine[], next: MedLine[], tz: string) {
  const ch = intakeChanges(was, next, tz);
  await Promise.all([
    ...ch.add.map((i) => api.addIntake(attackId, i)),
    ...ch.update.map(({ id, ...p }) => api.updateIntake(id, p)),
    ...ch.remove.map((id) => api.deleteIntake(id).catch((e: unknown) => {
      if (!(e instanceof ApiError && e.status === 404)) throw e; // уже удалён прошлой попыткой
    })),
  ]);
}

/** Новая запись, а на телефоне лежит незаконченная: сначала решаем, что с ней. */
function DraftChoice({ d, tz, meds, onResume, onNew }: {
  d: Draft; tz: string; meds: Medication[]; onResume: () => void; onNew: () => void;
}) {
  const nav = useNavigate();
  useBackButton(() => nav(-1));
  return (
    <main className="screen">
      <Card className="state">
        <Mascot pain={d.form.intensity} still />
        <p className="h">{t.draft.askTitle}</p>
        <p>{draftSummary(d, tz, meds)}</p>
        <button type="button" className="btn" onClick={onResume}>{t.draft.askResume}</button>
        <button type="button" className="btn ghost" onClick={onNew}>{t.draft.askNew}</button>
        <p className="hint">{t.draft.askHint}</p>
      </Card>
    </main>
  );
}

const flatHead = new URLSearchParams(window.location.search).get('flat') === '1';

export function Record() {
  const { id } = useParams();
  const attackId = id ? Number(id) : null;
  const me = useMe();
  const meds = useMedications();
  const triggers = useTriggers();
  const today = useToday();
  const attack = useAttack(attackId);
  const nav = useNavigate();
  const [params] = useSearchParams();
  // Источник формы выбирается один раз: дальше черновик обновляет сама форма.
  const [back] = useState(() => (parked && parked.attackId === attackId ? parked : null));
  const [draft] = useState(() => (attackId == null && !back ? currentDraft() : null));
  const [rejected] = useState(() => outboxItem(params.get('outbox') ?? ''));
  const [mode, setMode] = useState<'form' | 'ask' | 'draft'>(
    !draft || rejected ? 'form' : params.get('draft') === '1' ? 'draft' : 'ask');
  const [newId] = useState(newClientId);
  useEffect(() => {
    parked = null;
  }, []);

  const ready = me.data && meds.data && triggers.data && (attackId == null || attack.data);
  if (ready) {
    const tz = me.data!.tz;
    if (mode === 'ask') {
      return (
        <DraftChoice d={draft!} tz={tz} meds={meds.data!} onResume={() => setMode('draft')} onNew={() => {
          clearDraft();
          setMode('form');
        }} />
      );
    }
    let source: Source;
    if (back) source = { form: back.form, clientId: back.clientId };
    else if (attack.data) source = { form: formOfAttack(attack.data, tz), clientId: '' };
    else if (rejected) source = { form: formOfInput(rejected.body, tz), clientId: rejected.client_id, rejected: true };
    else if (mode === 'draft') source = { form: formOfDraft(draft!.form, tz), clientId: draft!.client_id };
    else source = { form: emptyForm(tz, params.get('date')), clientId: newId };
    if (rejected) source.rejected = true;
    return (
      <Form key={attackId ?? 'new'} tz={tz} attack={attack.data ?? null} meds={meds.data!}
        triggers={triggers.data!} last={today.data?.last_attack ?? null} source={source} />
    );
  }
  const failed = [meds, triggers, attack].find((q) => q.isError);
  return (
    <main className="screen">
      <BackOnly onBack={() => nav(-1)} />
      <Query q={{ data: undefined, isPending: !failed, isError: !!failed, refetch: () => failed?.refetch() }}>
        {() => null}
      </Query>
    </main>
  );
}

function BackOnly({ onBack }: { onBack: () => void }) {
  useBackButton(onBack);
  return null;
}
