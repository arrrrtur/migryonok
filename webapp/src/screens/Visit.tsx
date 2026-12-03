import { useNavigate } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import { keys, useDoctorLink, useMe, useMidas, useVisit } from '../api/hooks';
import type { DoctorLinkState, MidasState, VisitState } from '../api/types';
import { useSendReport } from '../api/useSendReport';
import { AddChip } from '../components/AddChip';
import { Card, Label, Query } from '../components/ui';
import { useToast } from '../components/useToast';
import { t } from '../i18n/ru';
import { dayMonth, fromLocalInput, hhmm, inTz, now, toLocalInput } from '../lib/time';
import { useBackButton, useMainButton } from '../telegram/buttons';
import { confirmDialog, copyText, haptic, shareLink } from '../telegram/init';

type Toast = (msg: string) => void;

/** Локальная дата YYYY-MM-DD как DateTime (для подписи «28 августа»). */
const dateOf = (localDate: string) => inTz(`${localDate}T12:00:00Z`, 'utc');

/** Дата приёма и подпись о напоминании за 3 дня. */
function VisitDate({ v, tz, toast }: { v: VisitState; tz: string; toast: Toast }) {
  const qc = useQueryClient();

  const save = async (fn: () => Promise<VisitState>) => {
    try {
      qc.setQueryData(keys.visit, await fn());
      haptic.success();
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
      ? t.visit.reminder(`${dayMonth(reminder)} в ${hhmm(reminder)}`)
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
  const refresh = () => qc.invalidateQueries({ queryKey: keys.visit });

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
            ? t.visit.midasLast(dayMonth(dateOf(last.local_date)), t.midas.points(last.score))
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

/** Полный адрес ссылки: сервер может вернуть только путь /d/<токен>. */
const absolute = (url: string) => (url.startsWith('/') ? window.location.origin + url : url);

/** Отправить врачу: PDF в чат и ссылка на 7 дней. */
function Send({ l, tz, toast, sendPdf, sending }: {
  l: DoctorLinkState;
  tz: string;
  toast: Toast;
  sendPdf: () => void;
  sending: boolean;
}) {
  const qc = useQueryClient();

  const create = async () => {
    try {
      qc.setQueryData(keys.doctorLink, await api.createDoctorLink());
      haptic.success();
    } catch {
      toast(t.common.saveError);
    }
  };

  const revoke = async () => {
    if (!(await confirmDialog(t.visit.linkRevoke + '?', t.visit.linkRevoke))) return;
    try {
      await api.revokeDoctorLink();
      qc.setQueryData<DoctorLinkState>(keys.doctorLink, { link: null });
      toast(t.visit.linkRevoked);
    } catch {
      toast(t.common.saveError);
    }
  };

  const copy = async (url: string) => {
    toast((await copyText(url)) ? t.visit.linkCopied : t.common.saveError);
  };

  const share = async (url: string) => {
    if (!(await shareLink(url, t.visit.shareText))) await copy(url);
  };

  const link = l.link;
  const url = link && absolute(link.url);

  return (
    <>
      <Label>{t.visit.send}</Label>
      <Card>
        <button type="button" className="cell" disabled={sending} onClick={sendPdf}>
          <span className="vi" aria-hidden="true">📄</span>
          <div className="grow">
            {t.visit.pdf}
            <div className="hint">{t.visit.pdfHint}</div>
          </div>
        </button>
        {!link || !url ? (
          <button type="button" className="cell" onClick={() => void create()}>
            <span className="vi" aria-hidden="true">🔗</span>
            <div className="grow">
              {t.visit.link}
              <div className="hint">{t.visit.linkHint}</div>
            </div>
          </button>
        ) : (
          <div className="vlink">
            <div className="row">
              <span className="vi" aria-hidden="true">🔗</span>
              <div className="grow">
                {t.visit.linkActive(`${dayMonth(inTz(link.expires_at, tz))}, ${hhmm(inTz(link.expires_at, tz))}`)}
                <div className="hint url">{url}</div>
              </div>
            </div>
            <div className="chips">
              <button type="button" className="chip on" onClick={() => void share(url)}>{t.visit.linkShare}</button>
              <button type="button" className="chip" onClick={() => void copy(url)}>{t.visit.linkCopy}</button>
              <button type="button" className="chip" onClick={() => void revoke()}>{t.visit.linkRevoke}</button>
            </div>
            <button type="button" className="btn link" onClick={() => void create()}>{t.visit.linkNew}</button>
          </div>
        )}
      </Card>
    </>
  );
}

export function Visit() {
  const nav = useNavigate();
  const me = useMe();
  const visit = useVisit();
  const midas = useMidas();
  const link = useDoctorLink();
  const [toast, showToast] = useToast();
  const report = useSendReport(showToast);
  const sendPdf = () => void report.send('3m');

  useBackButton(() => nav(-1));
  useMainButton({ text: t.visit.mainButton, onClick: sendPdf, loading: report.sending });

  const tz = me.data?.tz ?? 'UTC';

  return (
    <main className="screen with-main">
      <Query q={visit}>
        {(v) => (
          <>
            <VisitDate v={v} tz={tz} toast={showToast} />
            <Questions v={v} toast={showToast} />
          </>
        )}
      </Query>
      <Query q={midas}>{(m) => <MidasCard m={m} />}</Query>
      <Query q={link}>
        {(l) => <Send l={l} tz={tz} toast={showToast} sendPdf={sendPdf} sending={report.sending} />}
      </Query>
      {toast}
    </main>
  );
}
