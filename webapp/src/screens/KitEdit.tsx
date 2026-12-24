import { useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import { keys, useMe, useMedications } from '../api/hooks';
import type { MedKind, MedReminderInput, Medication } from '../api/types';
import { Card, Label, Query, SingleChips, Toggle } from '../components/ui';
import { useToast } from '../components/useToast';
import { t } from '../i18n/ru';
import { INTERVAL_PRESETS, MAX_INTERVAL, MIN_INTERVAL, nextDose } from '../lib/course';
import { dayMonth, nowIn } from '../lib/time';
import { useBackButton, useMainButton } from '../telegram/buttons';
import { haptic } from '../telegram/init';

const KINDS: MedKind[] = ['triptan', 'combination', 'nsaid', 'analgesic', 'other', 'preventive'];
const defaultLimit = (k: MedKind) => (k === 'preventive' ? null : k === 'triptan' || k === 'combination' ? 10 : 15);
const DEFAULT_INTERVAL = 28;

type Mode = 'daily' | 'interval';

/** Профилактика: курс и расписание «каждый день» или «раз в N дней». */
interface PreventiveState {
  courseStart: string;
  courseEnd: string;
  mode: Mode;
  interval: number;
  lastDose: string;
  remOn: boolean;
  remTime: string;
}

function preventiveState(med: Medication | null, today: string): PreventiveState {
  const r = med?.reminder;
  return {
    courseStart: med?.course_started_on ?? '',
    courseEnd: med?.course_ended_on ?? '',
    mode: r?.interval_days ? 'interval' : 'daily',
    interval: r?.interval_days ?? DEFAULT_INTERVAL,
    lastDose: r?.last_dose_on ?? today,
    remOn: r?.enabled ?? false,
    remTime: r?.local_time ?? '09:00',
  };
}

/** Тело PUT /medications/{id}/reminder: режим передаём всегда, чтобы переключение на «каждый день» сохранилось. */
function reminderBody(p: PreventiveState): MedReminderInput {
  const base = { enabled: p.remOn, local_time: p.remTime };
  return p.mode === 'interval' ? { ...base, interval_days: p.interval, last_dose_on: p.lastDose } : { ...base, interval_days: null };
}

function PreventiveFields({ p, set, today }: {
  p: PreventiveState; set: (patch: Partial<PreventiveState>) => void; today: string;
}) {
  const clamp = (n: number) => Math.max(MIN_INTERVAL, Math.min(MAX_INTERVAL, n));
  return (
    <>
      <Label>{t.kit.course}</Label>
      <Card>
        <div className="inp">
          <label htmlFor="course-start">{t.kit.courseStart}</label>
          <input id="course-start" type="date" value={p.courseStart} max={today}
            onChange={(e) => set({ courseStart: e.target.value, ...(e.target.value ? {} : { courseEnd: '' }) })} />
        </div>
        <div className="inp">
          <label htmlFor="course-end">{t.kit.courseEnd}</label>
          <input id="course-end" type="date" value={p.courseEnd} min={p.courseStart || undefined} max={today}
            disabled={!p.courseStart} placeholder={t.kit.courseOngoing} aria-describedby="course-hint"
            onChange={(e) => set({ courseEnd: e.target.value })} />
        </div>
        <p id="course-hint" className="hint" style={{ margin: '8px 0 0' }}>
          {p.courseStart && !p.courseEnd ? `${t.kit.courseEnd}: ${t.kit.courseOngoing}. ` : ''}{t.kit.courseHint}
        </p>
      </Card>
      <Label>{t.kit.howTaken}</Label>
      <Card className="formcol">
        <SingleChips ariaLabel={t.kit.howTaken} allowEmpty={false} value={p.mode}
          onChange={(m) => m && set({ mode: m })}
          options={[{ value: 'daily', label: t.kit.modeDaily }, { value: 'interval', label: t.kit.modeInterval }]} />
        {p.mode === 'interval' && (
          <>
            <div className="inp">
              <span>{t.kit.everyLabel}</span>
              <div className="step">
                <button type="button" aria-label={t.kit.fewer} onClick={() => set({ interval: clamp(p.interval - 1) })}>−</button>
                <b className="num" aria-live="polite">{t.kit.everyValue(p.interval)}</b>
                <button type="button" aria-label={t.kit.more} onClick={() => set({ interval: clamp(p.interval + 1) })}>+</button>
              </div>
            </div>
            <SingleChips ariaLabel={t.kit.everyLabel} allowEmpty={false}
              value={(INTERVAL_PRESETS as readonly number[]).includes(p.interval) ? String(p.interval) : null}
              onChange={(v) => v && set({ interval: Number(v) })}
              options={INTERVAL_PRESETS.map((n) => ({ value: String(n), label: t.kit.presets[n] }))} />
            <div className="inp">
              <label htmlFor="last-dose">{t.kit.lastDose}</label>
              <input id="last-dose" type="date" value={p.lastDose} max={today}
                onChange={(e) => e.target.value && set({ lastDose: e.target.value })} />
            </div>
          </>
        )}
        <div className="row">
          <span className="grow">{t.kit.remind}</span>
          <Toggle on={p.remOn} label={t.kit.remind} onChange={(remOn) => set({ remOn })} />
        </div>
        {p.remOn && (
          <div className="inp">
            <label htmlFor="med-rem">{t.kit.remindTime}</label>
            <input id="med-rem" type="time" value={p.remTime} onChange={(e) => set({ remTime: e.target.value || '09:00' })} />
          </div>
        )}
        {p.mode === 'interval' && (
          <p className="hint" style={{ margin: 0 }}>{t.kit.doseHint(dayMonth(nextDose(p.lastDose, p.interval)))}</p>
        )}
      </Card>
    </>
  );
}

function Form({ med, tz }: { med: Medication | null; tz: string }) {
  const nav = useNavigate();
  const qc = useQueryClient();
  const [toast, showToast] = useToast();
  const [name, setName] = useState(med?.name ?? '');
  const [dose, setDose] = useState(med?.dose ?? '');
  const [kind, setKind] = useState<MedKind>(med?.kind ?? 'nsaid');
  const [limit, setLimit] = useState<number | null>(med ? med.monthly_limit_days : 15);
  const today = nowIn(tz).toISODate()!;
  const [prev, setPrev] = useState(() => preventiveState(med, today));
  const [saving, setSaving] = useState(false);

  const back = () => nav(-1);

  const save = async () => {
    if (!name.trim()) return;
    setSaving(true);
    try {
      const course = kind === 'preventive'
        ? { course_started_on: prev.courseStart || null, course_ended_on: (prev.courseStart && prev.courseEnd) || null }
        : {};
      const body = { name: name.trim(), dose: dose.trim(), kind, monthly_limit_days: limit, ...course };
      const saved = med ? await api.updateMedication(med.id, body) : await api.createMedication(body);
      // Строка напоминания хранит и расписание «раз в N дней», поэтому сохраняем её, даже если
      // напоминание выключено.
      if (kind === 'preventive' && (prev.remOn || prev.mode === 'interval' || saved.reminder?.enabled)) {
        await api.setMedicationReminder(saved.id, reminderBody(prev));
      }
      await qc.invalidateQueries({ queryKey: keys.medications });
      haptic.success();
      back();
    } catch {
      showToast(t.common.saveError);
      setSaving(false);
    }
  };

  const courseOk = !prev.courseEnd || prev.courseEnd >= prev.courseStart;
  useMainButton({ text: t.common.save, onClick: () => void save(), enabled: !!name.trim() && courseOk, loading: saving });

  const toggleArchive = async () => {
    if (!med) return;
    await api.updateMedication(med.id, { archived: !med.archived });
    await qc.invalidateQueries({ queryKey: keys.medications });
    back();
  };

  return (
    <main className="screen with-main">
      <p className="h-xl">{med ? t.kit.editTitle : t.kit.newTitle}</p>
      <Card className="formcol">
        <label htmlFor="med-name">{t.kit.name}</label>
        <input id="med-name" className="field" value={name} maxLength={80} onChange={(e) => setName(e.target.value)} />
        <label htmlFor="med-dose">{t.kit.dose}</label>
        <input id="med-dose" className="field" value={dose} maxLength={80} placeholder={t.kit.dosePlaceholder}
          onChange={(e) => setDose(e.target.value)} />
      </Card>
      <p className="lab">{t.kit.kind}</p>
      <SingleChips
        ariaLabel={t.kit.kind}
        allowEmpty={false}
        options={KINDS.map((k) => ({ value: k, label: t.kit.kinds[k] }))}
        value={kind}
        onChange={(k) => {
          if (!k) return;
          setKind(k);
          setLimit(defaultLimit(k));
        }}
      />
      {kind !== 'preventive' ? (
        <Card className="formcol" >
          <div className="inp">
            <label htmlFor="med-limit">{t.kit.limit}</label>
            <input id="med-limit" type="number" inputMode="numeric" min={1} max={31} value={limit ?? ''}
              onChange={(e) => setLimit(e.target.value ? Math.max(1, Math.min(31, +e.target.value)) : null)} />
          </div>
          <p className="hint" style={{ margin: 0 }}>{t.kit.limitHint}</p>
        </Card>
      ) : (
        <PreventiveFields p={prev} today={today} set={(patch) => setPrev((x) => ({ ...x, ...patch }))} />
      )}
      {!courseOk && <p className="hint" role="alert">{t.kit.courseEndBeforeStart}</p>}
      {med && (
        <button type="button" className="btn danger" onClick={() => void toggleArchive()}>
          {med.archived ? t.kit.unarchive : t.kit.archive}
        </button>
      )}
      {toast}
    </main>
  );
}

export function KitEdit() {
  const { id } = useParams();
  const nav = useNavigate();
  const q = useMedications();
  const tz = useMe().data?.tz ?? 'UTC';
  useBackButton(() => nav(-1));
  if (id === 'new') return <Form med={null} tz={tz} />;
  const med = q.data?.find((m) => m.id === Number(id));
  if (med) return <Form key={med.id} med={med} tz={tz} />;
  return (
    <main className="screen">
      <Query q={q}>{() => <p className="hint">{t.common.loadError}</p>}</Query>
    </main>
  );
}
