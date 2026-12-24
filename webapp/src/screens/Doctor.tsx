// Вкладка «Врачу»: отчёт виден до отправки. Числа считает сервер, те же попадут в PDF и на страницу по ссылке.
import { useNavigate, useSearchParams } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import { keys, useDoctorLink, useMe, useReport, useVisit } from '../api/hooks';
import type { Attack, DoctorLinkState, DoctorReport, Period } from '../api/types';
import { useSendReport } from '../api/useSendReport';
import { DayStrip } from '../components/DayStrip';
import { Card, EmptyState, Query, SingleChips } from '../components/ui';
import { useToast } from '../components/useToast';
import { t } from '../i18n/ru';
import { painStyle } from '../lib/pain';
import { dayMonth, formatDuration, hhmm, inTz } from '../lib/time';
import { useMainButton } from '../telegram/buttons';
import { confirmDialog, copyText, haptic, shareLink } from '../telegram/init';

const PERIODS: Period[] = ['1m', '3m', '1y'];
const DEFAULT: Period = '3m';
const fmt = (v: number) => v.toLocaleString('ru-RU', { maximumFractionDigits: 1 });

const isEmpty = (r: DoctorReport) => r.filled_days === 0 && r.medicines.length === 0;

/** «24 ноября 2026» — год нужен: отчёт бывает за год. */
const fullDate = (date: string) => `${dayMonth(date)} ${date.slice(0, 4)}`;

function lasted(a: Attack): string {
  if (a.end_unknown) return t.today.endUnknown;
  if (!a.ended_at) return t.doctor.goes;
  return formatDuration(inTz(a.ended_at, 'utc').diff(inTz(a.started_at, 'utc')).toMillis());
}

function Numbers({ r }: { r: DoctorReport }) {
  return (
    <div className="kv">
      <div>
        <b>{r.pain_days}</b><span>{t.doctor.painDays(r.pain_days)}</span>
        {r.pain_days_per_month != null && <span className="sub">{t.doctor.perMonth(fmt(r.pain_days_per_month))}</span>}
      </div>
      <div><b>{r.med_days}</b><span>{t.doctor.medDays(r.med_days)}</span></div>
      <div><b>{r.attacks_count}</b><span>{t.doctor.attacks(r.attacks_count)}</span></div>
      <div><b>{r.avg_intensity != null ? fmt(r.avg_intensity) : t.doctor.none}</b><span>{t.doctor.avg}</span></div>
    </div>
  );
}

function Prep({ p, tz }: { p: DoctorReport['prep']; tz: string }) {
  const questions = p.questions ?? [];
  if (!p.midas && !p.visit_at && !questions.length) return null;
  const at = p.visit_at ? inTz(p.visit_at, tz) : null;
  return (
    <section>
      <h3>{t.doctor.prep}</h3>
      {at && <p>{t.doctor.visitAt(`${dayMonth(at.toISODate()!)}, ${hhmm(at)}`)}</p>}
      {p.midas && <p>{t.doctor.midas(t.midas.points(p.midas.score), dayMonth(p.midas.date))}</p>}
      {questions.length > 0 && <ul>{questions.map((q) => <li key={q}>{q}</li>)}</ul>}
    </section>
  );
}

/** Отчёт, каким его увидит врач. */
function Paper({ r, tz }: { r: DoctorReport; tz: string }) {
  return (
    <Card className="paper">
      <h2>{t.doctor.paper}</h2>
      <p className="hint">
        {t.doctor.range(fullDate(r.from), fullDate(r.to))}. {t.doctor.filled(r.filled_days, r.days)}.
      </p>
      <Numbers r={r} />
      <DayStrip calendar={r.calendar} months={r.months} />
      <Prep p={r.prep} tz={tz} />
      {r.medicines.length > 0 && (
        <section>
          <h3>{t.doctor.meds}</h3>
          {r.medicines.map((m) => (
            <p key={m.medication}>
              {m.medication}
              <span className="hint">
                {[t.doctor.medLine(m.days, m.intakes), m.answered > 0 && t.doctor.helped(m.helped, m.answered)].filter(Boolean).join(', ')}
              </span>
            </p>
          ))}
        </section>
      )}
      {r.top_triggers.length > 0 && (
        <section>
          <h3>{t.doctor.triggers}</h3>
          <p>{r.top_triggers.map((x) => `${x.title} ${t.insights.ofAttacks(x.count, r.attacks_count)}`).join(', ')}</p>
        </section>
      )}
      {r.recent_attacks.length > 0 && (
        <section>
          <h3>{t.doctor.recent}</h3>
          {r.recent_attacks.map((a) => (
            <p key={a.id} className="ra">
              <span className="dot" style={painStyle(a.intensity)}>{a.intensity}</span>
              <span>
                {dayMonth(a.local_date)}, {hhmm(inTz(a.started_at, a.tz))}
                <span className="hint">{lasted(a)}</span>
              </span>
            </p>
          ))}
          {r.attacks_count > r.recent_attacks.length && <p className="hint">{t.doctor.recentMore(r.attacks_count)}</p>}
        </section>
      )}
      <p className="hint">{t.doctor.disclaimer}</p>
    </Card>
  );
}

/** Полный адрес ссылки: сервер может вернуть только путь /d/<токен>. */
const absolute = (url: string) => (url.startsWith('/') ? window.location.origin + url : url);

/** Ссылка на 7 дней: создать, поделиться, отозвать. */
function DoctorLink({ l, tz, period, toast }: {
  l: DoctorLinkState; tz: string; period: Period; toast: (msg: string) => void;
}) {
  const qc = useQueryClient();
  const link = l.link;

  const create = async () => {
    try {
      qc.setQueryData(keys.doctorLink, await api.createDoctorLink(period));
      haptic.success();
    } catch {
      toast(t.common.saveError);
    }
  };
  const revoke = async () => {
    if (!(await confirmDialog(t.doctor.linkRevoke + '?', t.doctor.linkRevoke))) return;
    try {
      await api.revokeDoctorLink();
      qc.setQueryData<DoctorLinkState>(keys.doctorLink, { link: null });
      toast(t.doctor.linkRevoked);
    } catch {
      toast(t.common.saveError);
    }
  };
  const copy = async (url: string) => toast((await copyText(url)) ? t.doctor.linkCopied : t.common.saveError);

  if (!link) {
    return (
      <button type="button" className="cell" onClick={() => void create()}>
        <span className="vi" aria-hidden="true">🔗</span>
        <div className="grow">
          {t.doctor.link}
          <div className="hint">{t.doctor.linkHint(t.doctor.forPeriod[period])}</div>
        </div>
      </button>
    );
  }
  const url = link.url && absolute(link.url);
  const until = inTz(link.expires_at, tz);
  const share = async () => {
    if (!(await shareLink(url, t.doctor.shareText(t.doctor.forPeriod[link.period])))) await copy(url);
  };
  return (
    <div className="vlink">
      <div className="row">
        <span className="vi" aria-hidden="true">🔗</span>
        <div className="grow">
          {t.doctor.linkActive(t.doctor.forPeriod[link.period], `${dayMonth(until.toISODate()!)}, ${hhmm(until)}`)}
          <div className={`hint ${url ? 'url' : ''}`}>{url || t.doctor.linkHidden}</div>
        </div>
      </div>
      <div className="chips">
        {url && <button type="button" className="chip on" onClick={() => void share()}>{t.doctor.linkShare}</button>}
        {url && <button type="button" className="chip" onClick={() => void copy(url)}>{t.doctor.linkCopy}</button>}
        <button type="button" className="chip" onClick={() => void revoke()}>{t.doctor.linkRevoke}</button>
      </div>
      <button type="button" className="btn link" onClick={() => void create()}>
        {t.doctor.linkNew(t.doctor.forPeriod[period])}
      </button>
    </div>
  );
}

/** Вход в подготовку к приёму: когда приём и сколько вопросов. */
function PrepareCell({ tz }: { tz: string }) {
  const nav = useNavigate();
  const v = useVisit().data;
  const at = v?.visit ? inTz(v.visit.visit_at, tz) : null;
  const open = v?.questions.filter((q) => !q.done).length ?? 0;
  const state = [at && `${dayMonth(at.toISODate()!)}, ${hhmm(at)}`, open > 0 && t.doctor.questions(open)].filter(Boolean);
  return (
    <Card>
      <button type="button" className="cell" onClick={() => nav('/visit')}>
        <div className="grow">
          {t.doctor.prepare}
          <div className="hint">{state.join(' · ') || t.doctor.prepareHint}</div>
        </div>
        <span className="chev" aria-hidden="true">›</span>
      </button>
    </Card>
  );
}

export function Doctor() {
  // Период в адресе: после «Подготовки к приёму» выбор остаётся.
  const [params, setParams] = useSearchParams();
  const period = PERIODS.find((p) => p === params.get('p')) ?? DEFAULT;
  const tz = useMe().data?.tz ?? 'UTC';
  const q = useReport(period);
  const link = useDoctorLink();
  const [toast, showToast] = useToast();
  const report = useSendReport(showToast);
  const ready = !!q.data && !isEmpty(q.data);

  useMainButton({
    text: t.doctor.sendPdf, visible: ready, loading: report.sending === 'pdf', onClick: () => void report.send(period, 'pdf'),
  });

  return (
    <main className="screen with-tabs with-main">
      <h1 className="h-xl">{t.doctor.title}</h1>
      <SingleChips ariaLabel={t.doctor.period} allowEmpty={false} value={period}
        options={PERIODS.map((value) => ({ value, label: t.doctor.periods[value] }))}
        onChange={(p) => p && setParams({ p }, { replace: true })} />
      <PrepareCell tz={tz} />
      <Query q={q}>
        {(r) => (isEmpty(r) ? (
          <EmptyState text={t.doctor.emptyHint} title={t.doctor.empty} />
        ) : (
          <>
            <Paper r={r} tz={tz} />
            <Card>
              <button type="button" className="cell" disabled={!!report.sending} onClick={() => void report.send(period, 'csv')}>
                <span className="vi" aria-hidden="true">📊</span>
                <div className="grow">
                  {t.doctor.csv}
                  <div className="hint">{t.doctor.csvHint}</div>
                </div>
              </button>
              {link.data && <DoctorLink l={link.data} tz={tz} period={period} toast={showToast} />}
            </Card>
          </>
        ))}
      </Query>
      {toast}
    </main>
  );
}
