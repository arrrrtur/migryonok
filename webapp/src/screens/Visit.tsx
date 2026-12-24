import { useNavigate } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import { keys, useMe, useMidas, useVisit } from '../api/hooks';
import type { MidasState, VisitState } from '../api/types';
import { AddChip } from '../components/AddChip';
import { Card, Label, Query } from '../components/ui';
import { useToast } from '../components/useToast';
import { t } from '../i18n/ru';
import { dayMonth, fromLocalInput, hhmm, inTz, now, toLocalInput } from '../lib/time';
import { useBackButton } from '../telegram/buttons';
import { haptic } from '../telegram/init';

type Toast = (msg: string) => void;


/** Дата приёма и подпись о напоминании за 3 дня. */
function VisitDate({ v, tz, toast }: { v: VisitState; tz: string; toast: Toast }) {
  const qc = useQueryClient();

  const save = async (fn: () => Promise<VisitState>) => {
    try {
      qc.setQueryData(keys.visit, await fn());
      haptic.success();
      await qc.invalidateQueries({ queryKey: ['report'] });
    } catch {
      toast(t.common.saveError);
    }
  };

  const onChange = (value: string) => {
    const at = fromLocalInput(value, tz);
    if (!at) return;
    if (inTz(at, tz) <= now()) {
      toast(t.visit.past);
      return;
    }
    void save(() => api.setVisit(at));
  };

  const reminder = v.reminder_at ? inTz(v.reminder_at, tz) : null;
  const hint = !v.visit
    ? t.visit.reminderNone
    : reminder
      ? t.visit.reminder(`${dayMonth(reminder.toISODate()!)} в ${hhmm(reminder)}`)
      : t.visit.reminderTooSoon;

  return (
    <Card>
      <div className="inp">
        <label htmlFor="visit-at">{t.visit.when}</label>
        <input id="visit-at" type="datetime-local" aria-label={t.visit.whenAria}
          value={v.visit ? toLocalInput(v.visit.visit_at, tz) : ''}
          onChange={(e) => onChange(e.target.value)} />
      </div>
      <p className="hint muted-p">{hint}</p>
      {v.visit && (
        <button type="button" className="btn link" onClick={() => void save(api.clearVisit)}>
          {t.visit.clear}
        </button>
      )}
    </Card>
  );
}

/** Вопросы к врачу: добавить, отметить заданные, убрать отмеченные. */
function Questions({ v, toast }: { v: VisitState; toast: Toast }) {
  const qc = useQueryClient();
  const refresh = () => Promise.all([
    qc.invalidateQueries({ queryKey: keys.visit }), qc.invalidateQueries({ queryKey: ['report'] }),
  ]);

  const run = async (fn: () => Promise<unknown>) => {
    try {
      await fn();
    } catch {
      toast(t.common.saveError);
    }
    await refresh();
  };

  const toggle = (id: number, done: boolean) => {
    haptic.selection();
    // Оптимистично: галочка ставится сразу.
    qc.setQueryData<VisitState>(keys.visit, (old) => old && {
      ...old,
      questions: old.questions.map((q) => (q.id === id ? { ...q, done } : q)),
    });
    void run(() => api.setQuestionDone(id, done));
  };

  const anyDone = v.questions.some((q) => q.done);

  return (
    <>
      <Label>{t.visit.questions}</Label>
      <Card>
        {v.questions.length === 0 && <p className="hint">{t.visit.questionsEmpty}</p>}
        <div className="list">
          {v.questions.map((q) => (
            <button key={q.id} type="button" role="checkbox" aria-checked={q.done}
              className={`vq ${q.done ? 'done' : ''}`} onClick={() => toggle(q.id, !q.done)}>
              <span className="box" aria-hidden="true">{q.done ? '✓' : ''}</span>
              <span className="grow">{q.text}</span>
            </button>
          ))}
        </div>
        <div className="chips" style={{ marginTop: 10 }}>
          <AddChip label={t.visit.add} placeholder={t.visit.addPlaceholder} maxLength={300}
            onAdd={(text) => void run(() => api.addQuestion(text))} />
        </div>
        {anyDone && (
          <button type="button" className="btn link" onClick={() => void run(api.clearDoneQuestions)}>
            {t.visit.clearDone}
          </button>
        )}
      </Card>
      <p className="hint" style={{ margin: '-4px 4px 12px' }}>{t.visit.questionsHint}</p>
    </>
  );
}

/** Карточка MIDAS: последний результат и вход в опросник. */
function MidasCard({ m }: { m: MidasState }) {
  const nav = useNavigate();
  const last = m.results[0];
  return (
    <>
      <Label>{t.visit.midas}</Label>
      <Card>
        <p className="muted-p" style={{ marginTop: 0 }}>
          {last
            ? t.visit.midasLast(dayMonth(last.local_date), t.midas.points(last.score))
            : t.visit.midasNever}
        </p>
        {last && m.due && <p className="hint muted-p">{t.visit.midasDue}</p>}
        <p className="hint muted-p">{t.midas.note}</p>
        <button type="button" className={`btn ${m.due ? '' : 'ghost'}`} style={{ marginTop: 10 }}
          onClick={() => nav('/midas')}>
          {t.visit.midasStart}
        </button>
      </Card>
    </>
  );
}

export function Visit() {
  const nav = useNavigate();
  const me = useMe();
  const visit = useVisit();
  const midas = useMidas();
  const [toast, showToast] = useToast();

  useBackButton(() => nav(-1));

  const tz = me.data?.tz ?? 'UTC';

  return (
    <main className="screen">
      <h1 className="h-xl">{t.visit.title}</h1>
      <Query q={visit}>
        {(v) => (
          <>
            <VisitDate v={v} tz={tz} toast={showToast} />
            <Questions v={v} toast={showToast} />
          </>
        )}
      </Query>
      <Query q={midas}>{(m) => <MidasCard m={m} />}</Query>
      {toast}
    </main>
  );
}
