import { useCallback, useEffect, useMemo, useReducer, useRef, useState, type ReactNode } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router';
import { DateTime } from 'luxon';
import { api } from '../api/client';
import { invalidateDiary, useAttack, useMe, useMedications, useToday, useTriggers } from '../api/hooks';
import type {
  Attack, AuraDuration, AuraTiming, AuraType, Character, DurationBucket, Impact, Medication, Radiate, SidePattern,
  Symptom, Trigger, Zone, ZoneId,
} from '../api/types';
import { AddChip } from '../components/AddChip';
import { HeadMini, HeadPicker } from '../components/HeadPicker';
import { PainScale } from '../components/PainScale';
import { PillIcon } from '../components/PillIcon';
import { Card, Label, MultiChips, Query, SingleChips, Toggle } from '../components/ui';
import { useToast } from '../components/useToast';
import { ZoneSummary } from '../components/ZoneSummary';
import { t } from '../i18n/ru';
import { deleteAttackWithUndo } from '../lib/deleteAttack';
import { clearDraft, currentDraft, newClientId, saveDraft, type Draft } from '../lib/draft';
import { enqueue, isRetryable } from '../lib/outbox';
import { hasRedFlag, RED_FLAGS } from '../lib/redFlags';
import { detailsSummary } from '../lib/recordSummary';
import { cycleZone, isWhole, sortZones, toggleWhole, zoneName } from '../lib/zones';
import { formatDuration, hhmm, inTz, now as nowUtc } from '../lib/time';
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

interface MedLine {
  qty: number;
  time: string;
  intakeId?: number;
}

export interface FormState {
  intensity: number;
  zones: Zone[];
  side: SidePattern | null;
  radiates: Radiate[];
  character: Character[];
  triggers: number[];
  symptoms: string[];
  impact: Impact | null;
  auraTypes: AuraType[];
  auraDuration: AuraDuration | null;
  auraTiming: AuraTiming | null;
  bucket: DurationBucket;
  /** Локальное время начала, ISO без зоны (yyyy-MM-ddTHH:mm) в зоне пользователя. */
  start: string;
  stillHurts: boolean;
  meds: Record<number, MedLine>;
  note: string;
}

type Action = Partial<FormState> | ((s: FormState) => Partial<FormState>);
const reducer = (s: FormState, a: Action): FormState => ({ ...s, ...(typeof a === 'function' ? a(s) : a) });

function initialState(tz: string, a: Attack | null, pastDate: string | null): FormState {
  const local = (iso: string) => inTz(iso, tz).toFormat("yyyy-MM-dd'T'HH:mm");
  if (!a) {
    // Запись задним числом из календаря: начало в 12:00 выбранного дня, длительность «1–4 ч».
    const past = pastDate && /^\d{4}-\d{2}-\d{2}$/.test(pastDate) && pastDate < nowUtc().setZone(tz).toISODate()!;
    return {
      intensity: 6, zones: [], side: null, radiates: [], character: [], triggers: [], symptoms: [],
      impact: null, auraTypes: [], auraDuration: null, auraTiming: null,
      bucket: past ? '1to4h' : 'ongoing', start: past ? `${pastDate}T12:00` : local(nowUtc().toISO()!),
      stillHurts: true, meds: {}, note: '',
    };
  }
  const meds: Record<number, MedLine> = {};
  for (const i of a.intakes) {
    meds[i.medication_id] = { qty: i.qty, time: hhmm(inTz(i.taken_at, tz)), intakeId: i.id };
  }
  return {
    intensity: a.intensity, zones: a.zones, side: a.side_pattern, radiates: a.radiates, character: a.character,
    triggers: a.trigger_ids, symptoms: a.symptoms, bucket: a.duration_bucket ?? (a.ended_at ? '1to4h' : 'ongoing'),
    impact: a.impact ?? null, auraTypes: a.aura_types ?? [], auraDuration: a.aura_duration ?? null,
    auraTiming: a.aura_timing ?? null,
    start: local(a.started_at), stillHurts: a.ended_at == null, meds, note: a.note,
  };
}

/** Момент приёма: время «на часах» в день начала приступа (или сегодня). */
function takenAt(time: string, start: DateTime, tz: string): string {
  const [h, m] = time.split(':').map(Number);
  let dt = start.setZone(tz).set({ hour: h, minute: m, second: 0, millisecond: 0 });
  if (dt < start.minus({ hours: 12 })) dt = dt.plus({ days: 1 });
  const n = nowUtc();
  return (dt > n ? n : dt).toUTC().toISO()!;
}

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

function MedRow({ med, line, index, defaultTime, onChange }: {
  med: Medication; line: MedLine | undefined; index: number; defaultTime: string; onChange: (l: MedLine | null) => void;
}) {
  const qty = line?.qty ?? 0;
  const set = (q: number) => {
    haptic.selection();
    onChange(q > 0 ? { qty: q, time: line?.time ?? defaultTime, intakeId: line?.intakeId } : null);
  };
  return (
    <div className="med">
      <PillIcon index={index} />
      <div className="grow">
        {med.name}
        <div className="hint">
          {[med.dose, qty > 0 ? null : t.record.medFromKit].filter(Boolean).join(' · ')}
          {qty > 0 && (
            <>
              {' · '}
              <input type="time" className="inline-time" aria-label={`${t.record.takenAt}: ${med.name}`}
                value={line!.time} onChange={(e) => e.target.value && onChange({ ...line!, time: e.target.value })} />
            </>
          )}
        </div>
      </div>
      <div className="step">
        <button type="button" aria-label={`${t.record.less}: ${med.name}`} onClick={() => set(Math.max(0, qty - 1))}>−</button>
        <b className="num" aria-live="polite">{qty}</b>
        <button type="button" aria-label={`${t.record.more}: ${med.name}`} onClick={() => set(Math.min(20, qty + 1))}>+</button>
      </div>
    </div>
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

function Form({ tz, attack, meds, triggers, last, pastDate, draft }: {
  tz: string; attack: Attack | null; meds: Medication[]; triggers: Trigger[]; last: Attack | null; pastDate: string | null;
  draft: Draft | null;
}) {
  const nav = useNavigate();
  const [toast, showToast] = useToast();
  const [s, set] = useReducer(reducer, null, () =>
    // Поля, которых не было в черновике (старая версия формы), берём из начального состояния.
    draft ? { ...initialState(tz, null, null), ...draft.form } : initialState(tz, attack, pastDate));
  const [clientId] = useState(() => draft?.client_id ?? newClientId());
  const finishDraft = useDraftAutosave(!attack, clientId, s);
  const [extraTriggers, setExtraTriggers] = useState<Trigger[]>([]);
  const [showFlags, setShowFlags] = useState(() => s.symptoms.some((x) => (RED_FLAGS as readonly string[]).includes(x)));
  const [saving, setSaving] = useState(false);
  const [headOpen, setHeadOpen] = useState(false);
  const [moreOpen, setMoreOpen] = useState(false);

  useEffect(() => {
    setVerticalSwipe(false); // ползунок и схема не должны закрывать приложение свайпом
    return () => setVerticalSwipe(true);
  }, []);

  const startDt = useMemo(() => DateTime.fromISO(s.start, { zone: tz }), [s.start, tz]);
  const activeMeds = meds.filter((m) => !m.archived && (m.kind !== 'preventive' || s.meds[m.id]));
  const allTriggers = [...triggers, ...extraTriggers.filter((x) => !triggers.some((y) => y.id === x.id))];
  const aura = s.symptoms.includes('aura');
  const redFlag = hasRedFlag({ symptoms: s.symptoms, auraTypes: s.auraTypes, auraDuration: s.auraDuration });

  const save = async (thenQuiet = false) => {
    setSaving(true);
    try {
      const started = startDt.toUTC().toISO()!;
      const ongoing = s.bucket === 'ongoing';
      const body = {
        intensity: s.intensity, zones: s.zones, side_pattern: s.side, radiates: s.radiates,
        character: s.character, symptoms: s.symptoms as Symptom[], trigger_ids: s.triggers, note: s.note,
        impact: s.impact,
        // Подробности ауры без отметки «Аура» не храним: сервер их тоже очищает.
        aura_types: aura ? s.auraTypes : [], aura_duration: aura ? s.auraDuration : null,
        aura_timing: aura ? s.auraTiming : null,
        started_at: started, duration_bucket: s.bucket,
        ...(ongoing ? { ended_at: s.stillHurts ? null : nowUtc().toISO()! } : {}),
        ...(thenQuiet ? { quiet_mode_used: true } : {}),
      };
      let saved: Attack;
      if (!attack) {
        const input = {
          ...body,
          client_id: clientId,
          intakes: Object.entries(s.meds).map(([id, l]) => ({
            medication_id: Number(id), qty: l.qty, taken_at: takenAt(l.time, startDt, tz),
          })),
        };
        try {
          saved = await api.createAttack(input);
        } catch (e) {
          if (!isRetryable(e)) throw e;
          // Нет сети: запись остаётся на телефоне и уйдёт сама, главная покажет «Нет сети».
          enqueue(input);
          finishDraft();
          haptic.success();
          nav(-1);
          return;
        }
        finishDraft();
      } else {
        saved = await api.updateAttack(attack.id, body);
        await syncIntakes(attack, s.meds, startDt, tz);
      }
      await invalidateDiary();
      haptic.success();
      if (thenQuiet) nav(`/quiet/${saved.id}`, { replace: true });
      else nav(-1);
    } catch {
      haptic.error();
      showToast(t.common.saveError);
      setSaving(false);
    }
  };

  useMainButton({ text: t.record.save, onClick: () => void save(), loading: saving });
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

  const nowLocal = nowUtc().setZone(tz);
  const when = startDt.hasSame(nowLocal, 'day')
    ? `${t.record.today}, ${hhmm(startDt)}`
    : `${startDt.day} ${t.monthsGen[startDt.month - 1]}, ${hhmm(startDt)}`;

  return (
    <main className="screen with-main">
      <p className="rec-title">{attack ? t.record.editTitle : t.record.titleAt(when)}</p>

      <PainScale value={s.intensity} onChange={(intensity) => set({ intensity })} />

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
            <MedRow key={m.id} med={m} index={i} line={s.meds[m.id]} defaultTime={hhmm(nowLocal)}
              onChange={(l) => set((st) => {
                const next = { ...st.meds };
                if (l) next[m.id] = l;
                else delete next[m.id];
                return { meds: next };
              })} />
          ))}
          <button type="button" className="btn ghost" style={{ marginTop: 8 }} onClick={() => nav('/kit/new')}>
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
              onChange={(b) => b && set({ bucket: b })}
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
                  <Toggle on={s.stillHurts} label={t.record.stillHurts} onChange={(stillHurts) => set({ stillHurts })} />
                </div>
                <div className="hint" style={{ marginTop: 6 }}>
                  {s.stillHurts ? t.record.stillHint : t.record.endedAt(hhmm(nowLocal))}
                </div>
              </>
            ) : (
              <div className="inp">
                <label htmlFor="rec-start">{t.record.startedAt}</label>
                <input id="rec-start" type="datetime-local" value={s.start}
                  max={nowLocal.toFormat("yyyy-MM-dd'T'HH:mm")}
                  onChange={(e) => e.target.value && set({ start: e.target.value })} />
              </div>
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

/** Приёмы при редактировании: новые — POST, изменённые — PATCH, убранные — DELETE. */
async function syncIntakes(attack: Attack, meds: Record<number, MedLine>, start: DateTime, tz: string) {
  const ops: Promise<unknown>[] = [];
  for (const i of attack.intakes) {
    const line = meds[i.medication_id];
    if (!line) ops.push(api.deleteIntake(i.id));
    else if (line.qty !== i.qty) ops.push(api.updateIntake(i.id, { qty: line.qty }));
  }
  for (const [id, line] of Object.entries(meds)) {
    if (!line.intakeId) {
      ops.push(api.addIntake(attack.id, { medication_id: Number(id), qty: line.qty, taken_at: takenAt(line.time, start, tz) }));
    }
  }
  await Promise.all(ops);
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
  // «Дописать» на главной: форма из черновика. Читаем один раз — дальше форма сама его обновляет.
  const [draft] = useState(() => (attackId == null && params.get('draft') === '1' ? currentDraft() : null));

  const ready = me.data && meds.data && triggers.data && (attackId == null || attack.data);
  if (ready) {
    return (
      <Form key={attackId ?? 'new'} tz={me.data!.tz} attack={attack.data ?? null} meds={meds.data!}
        triggers={triggers.data!} last={today.data?.last_attack ?? null} pastDate={params.get('date')} draft={draft} />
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
