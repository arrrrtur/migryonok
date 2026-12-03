import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { Bar, BarChart, Cell, LabelList, ResponsiveContainer, XAxis } from 'recharts';
import { api, ApiError } from '../api/client';
import { keys, useStats } from '../api/hooks';
import type { Course, CycleShare, Period, Stats } from '../api/types';
import { PillIcon } from '../components/PillIcon';
import { Card, EmptyState, Query, SingleChips } from '../components/ui';
import { useToast } from '../components/useToast';
import { t } from '../i18n/ru';
import { painHex, painVar } from '../lib/pain';
import { dayMonth } from '../lib/time';
import { useMainButton } from '../telegram/buttons';
import { askWriteAccess, haptic } from '../telegram/init';

const PERIODS: Period[] = ['1m', '3m', '1y'];
/** Высота самого высокого столбца в карточке курса. */
const BAR_PX = 80;
const fmt = (v: number) => v.toLocaleString('ru-RU', { maximumFractionDigits: 1 });

/** «▼ 2,3 к прошлым 3 мес.»: уменьшение — улучшение, без оценок при росте. */
function Delta({ cur, prev, period }: { cur: number | null; prev: number | null; period: Period }) {
  if (cur == null || prev == null) return null;
  const d = Math.round((cur - prev) * 10) / 10;
  if (d === 0) return <span className="dn same">{t.dynamics.same}</span>;
  return (
    <span className={`dn ${d < 0 ? 'better' : 'worse'}`}>
      {d < 0 ? '▼' : '▲'} {fmt(Math.abs(d))} {t.dynamics.deltaPrev[period]}
    </span>
  );
}

function Chart({ s }: { s: Stats }) {
  const data = s.bars.map((b, i) => ({
    ...b,
    tick: i === 0 || s.bars[i - 1].label !== b.label ? b.label : '',
  }));
  return (
    <div className="chart" role="img" aria-label={s.bars.map((b) => `${b.label}: ${b.pain_days}`).join(', ')}>
      <ResponsiveContainer width="100%" height={150}>
        <BarChart data={data} margin={{ top: 18, right: 0, bottom: 0, left: 0 }} barCategoryGap="18%">
          <XAxis dataKey="start" tickFormatter={(_, i) => data[i]?.tick ?? ''} interval={0} tickLine={false}
            axisLine={false} tick={{ fontSize: 11, fill: 'var(--mg-hint)' }} />
          <Bar dataKey="pain_days" radius={[6, 6, 2, 2]} minPointSize={4} isAnimationActive={false}>
            {data.map((b) => (
              <Cell key={b.start} fill={b.avg_intensity != null ? painHex(b.avg_intensity) : 'var(--mg-separator)'} />
            ))}
            <LabelList dataKey="pain_days" position="top" style={{ fontSize: 11, fill: 'var(--mg-hint)' }} />
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  );
}

/** «▼ 57% меньше дней с болью»: снижение — улучшение, рост — нейтрально, без вердикта. */
function CourseDelta({ pct }: { pct: number | null }) {
  if (pct == null) return null;
  if (pct === 0) return <p className="dn same">{t.dynamics.samePct}</p>;
  return pct < 0
    ? <p className="dn better">▼ {t.dynamics.fewerPct(-pct)}</p>
    : <p className="dn worse">{t.dynamics.morePct(pct)}</p>;
}

/** Карточка «было — стало» курса профилактики. */
function CourseCard({ c, i }: { c: Course; i: number }) {
  const months = Math.floor(c.course_days / 30);
  const max = Math.max(1, ...c.bars.map((b) => b.pain_days));
  return (
    <Card className="course">
      <div className="row">
        <PillIcon index={i + 3} round />
        <div className="grow">
          <b>{c.medication}</b>
          <div className="hint">
            {c.ended_on
              ? t.dynamics.courseEnded(dayMonth(c.started_on), dayMonth(c.ended_on))
              : t.dynamics.courseSince(dayMonth(c.started_on), months)}
          </div>
        </div>
      </div>
      <div className="vs">
        {c.before_per_month != null && (
          <>
            <div>
              <small>{t.dynamics.before}</small>
              <b className="num">{fmt(c.before_per_month)}</b>
              <small>{t.dynamics.perMonth}</small>
            </div>
            <span aria-hidden="true">→</span>
          </>
        )}
        <div>
          <small>{t.dynamics.onCourse}</small>
          <b className="num">{fmt(c.after_per_month)}</b>
          <small>{t.dynamics.perMonth}</small>
        </div>
      </div>
      <CourseDelta pct={c.change_pct} />
      <div className="cbars" role="img" aria-label={c.bars.map((b) => `${b.label}: ${b.pain_days}`).join(', ')}>
        {c.bars.map((b, k) => (
          <div key={b.start} className={`cb${b.on_course && !c.bars[k - 1]?.on_course && k > 0 ? ' split' : ''}`}>
            <em>{b.pain_days}</em>
            <i style={{
              height: Math.max(4, (b.pain_days / max) * BAR_PX),
              background: b.avg_intensity != null ? painVar(b.avg_intensity) : 'var(--mg-separator)',
            }} />
            <span>{b.label}</span>
          </div>
        ))}
      </div>
      <p className="hint" style={{ margin: 0 }}>
        {c.before_per_month == null && `${t.dynamics.noBaseline} `}
        {c.months_to_review > 0 ? t.dynamics.reviewLeft(c.months_to_review) : t.dynamics.review}
      </p>
    </Card>
  );
}

/** Приступы около начала месячных: частота, без диагноза. */
function CycleCard({ c }: { c: CycleShare }) {
  return (
    <Card>
      <p className="h">{t.cycle.title}</p>
      {c.starts ? (
        <p style={{ margin: '6px 0 0' }}><b>{t.cycle.share(c.in_window, c.attacks)}</b>{t.cycle.shareTail}</p>
      ) : (
        <p className="hint">{t.cycle.noStarts}</p>
      )}
      <p className="hint" style={{ margin: '8px 0 0' }}>{t.cycle.note}</p>
    </Card>
  );
}

function Content({ s }: { s: Stats }) {
  const empty = s.pain_days_per_month === 0 && s.avg_intensity == null;
  const maxTrig = Math.max(1, ...s.top_triggers.map((x) => x.count));
  return (
    <>
      {s.courses?.map((c, i) => <CourseCard key={c.medication_id} c={c} i={i} />)}
      <div className="kpi">
        <Card>
          <small>{t.dynamics.painDays}</small>
          <b>{fmt(s.pain_days_per_month)}</b>
          <Delta cur={s.pain_days_per_month} prev={s.pain_days_per_month_prev} period={s.period} />
        </Card>
        <Card>
          <small>{t.dynamics.avg}</small>
          <b>{s.avg_intensity != null ? fmt(s.avg_intensity) : '—'}</b>
          <Delta cur={s.avg_intensity} prev={s.avg_intensity_prev} period={s.period} />
        </Card>
      </div>
      {s.chronic_hint && <div className="warn" role="note">{t.dynamics.chronic}</div>}
      {empty ? (
        <EmptyState text={t.dynamics.empty} />
      ) : (
        <>
          <Card>
            <p className="h">{s.bar_unit === 'week' ? t.dynamics.weeks : t.dynamics.months}</p>
            <Chart s={s} />
          </Card>
          <Card>
            <p className="h">{t.dynamics.triggers}</p>
            {s.top_triggers.length ? (
              <div style={{ marginTop: 6 }}>
                {s.top_triggers.map((x) => (
                  <div key={x.title} className="hb">
                    <span>{x.title}</span>
                    <i style={{ width: `${(x.count / maxTrig) * 100}%` }} />
                    <em>{x.count}</em>
                  </div>
                ))}
              </div>
            ) : (
              <p className="hint">{t.dynamics.triggersEmpty}</p>
            )}
          </Card>
          {s.cycle && <CycleCard c={s.cycle} />}
          <Card>
            <p className="h">{t.dynamics.effect}</p>
            {s.effectiveness.length ? (
              <div style={{ marginTop: 4 }}>
                {s.effectiveness.map((e) => (
                  <div key={e.medication} className="eff">
                    <span>{e.medication}</span>
                    <span className="hint num">{t.dynamics.helped(e.helped, e.total)}</span>
                    <div className="mt" aria-hidden="true">
                      {Array.from({ length: e.total }, (_, i) => <i key={i} className={i < e.helped ? 'y' : ''} />)}
                    </div>
                  </div>
                ))}
              </div>
            ) : (
              <p className="hint">{t.dynamics.effectEmpty}</p>
            )}
          </Card>
        </>
      )}
    </>
  );
}

export default function Dynamics() {
  const [period, setPeriod] = useState<Period>('3m');
  const stats = useStats(period);
  const qc = useQueryClient();
  const [toast, showToast] = useToast();
  const [sending, setSending] = useState(false);

  const report = async () => {
    setSending(true);
    try {
      try {
        await api.reportPdf(period);
      } catch (e) {
        if (!(e instanceof ApiError) || e.status !== 409) throw e;
        // Бот не может писать: просим разрешение и пробуем ещё раз.
        if (!(await askWriteAccess())) {
          showToast(t.dynamics.reportNeedsWrite);
          return;
        }
        await api.patchMe({ write_access: true });
        await qc.invalidateQueries({ queryKey: keys.me });
        await api.reportPdf(period);
      }
      haptic.success();
      showToast(t.dynamics.reportSent);
    } catch (e) {
      showToast(e instanceof ApiError && e.status === 429 ? t.dynamics.reportWait : t.common.saveError);
    } finally {
      setSending(false);
    }
  };

  useMainButton({ text: t.dynamics.report, onClick: () => void report(), loading: sending });

  return (
    <main className="screen with-tabs with-main-tabs">
      <div style={{ marginBottom: 'var(--mg-space-gap)' }}>
        <SingleChips ariaLabel={t.tabs.dynamics} allowEmpty={false} value={period}
          onChange={(p) => p && setPeriod(p)}
          options={PERIODS.map((p) => ({ value: p, label: t.dynamics.periods[p] }))} />
      </div>
      <Query q={stats}>{(s) => <Content s={s} />}</Query>
      {toast}
    </main>
  );
}
