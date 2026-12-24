import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { useInsights } from '../api/hooks';
import type { Course, CycleShare, DayPart, InsightMonth, Insights as InsightsData } from '../api/types';
import { PillIcon } from '../components/PillIcon';
import { Card, EmptyState, Query } from '../components/ui';
import { t } from '../i18n/ru';
import { conclusion } from '../lib/insights';
import { painVar } from '../lib/pain';
import { dayMonth, formatDuration } from '../lib/time';
import { haptic } from '../telegram/init';

/** Высота самого высокого столбца в карточке курса и на графике месяцев. */
const BAR_PX = 80;
/** На меньшем числе приступов или ответов закономерность случайна. */
const MIN_COUNT = 3;
const PARTS: DayPart[] = ['morning', 'day', 'evening', 'night'];
const fmt = (v: number) => v.toLocaleString('ru-RU', { maximumFractionDigits: 1 });
const monthName = (m: InsightMonth) => t.monthsNom[Number(m.month.slice(5)) - 1].toLowerCase();

/** «▼ 57% меньше дней с болью»: снижение — улучшение, рост — нейтрально, без вердикта. */
function CourseDelta({ pct }: { pct: number | null }) {
  if (pct == null) return null;
  if (pct === 0) return <p className="dn same">{t.insights.samePct}</p>;
  return pct < 0
    ? <p className="dn better">▼ {t.insights.fewerPct(-pct)}</p>
    : <p className="dn worse">{t.insights.morePct(pct)}</p>;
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
              ? t.insights.courseEnded(dayMonth(c.started_on), dayMonth(c.ended_on))
              : t.insights.courseSince(dayMonth(c.started_on), months)}
          </div>
        </div>
      </div>
      <div className="vs">
        {c.before_per_month != null && (
          <>
            <div>
              <small>{t.insights.before}</small>
              <b className="num">{fmt(c.before_per_month)}</b>
              <small>{t.insights.perMonth(c.before_per_month)}</small>
            </div>
            <span aria-hidden="true">→</span>
          </>
        )}
        <div>
          <small>{t.insights.onCourse}</small>
          <b className="num">{fmt(c.after_per_month)}</b>
          <small>{t.insights.perMonth(c.after_per_month)}</small>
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
        {c.before_per_month == null && `${t.insights.noBaseline} `}
        {c.months_to_review > 0 ? t.insights.reviewLeft(c.months_to_review) : t.insights.review}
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

/** Дни с болью по месяцам; касание показывает итоги месяца. */
function Months({ months }: { months: InsightMonth[] }) {
  const [sel, setSel] = useState(months.length - 1);
  const strip = useRef<HTMLDivElement>(null);
  // Свежие месяцы справа: с них и начинаем.
  useEffect(() => {
    if (strip.current) strip.current.scrollLeft = strip.current.scrollWidth;
  }, []);
  const max = Math.max(1, ...months.map((m) => m.pain_days));
  const m = months[Math.min(sel, months.length - 1)];
  return (
    <Card>
      <p className="h">{t.insights.painDays}</p>
      <div className="mon" ref={strip}>
        {months.map((x, i) => (
          <button key={x.month} type="button" aria-pressed={x === m} aria-label={t.insights.monthAria(monthName(x), x.pain_days)}
            onClick={() => {
              haptic.selection();
              setSel(i);
            }}>
            <span className="bar">
              <b>{x.pain_days}</b>
              <i style={{ height: Math.max(3, (x.pain_days / max) * BAR_PX) }} />
            </span>
            {monthName(x)}
            <small>{!x.full && x.days > 0 ? t.insights.partial(x.days) : ''}</small>
          </button>
        ))}
      </div>
      <div className="kv">
        <div><b>{m.avg_intensity != null ? fmt(m.avg_intensity) : t.insights.none}</b><span>{t.insights.avg}</span></div>
        <div>
          <b>{m.avg_duration_min != null ? formatDuration(m.avg_duration_min * 60_000) : t.insights.none}</b>
          <span>{t.insights.duration}</span>
        </div>
        <div><b>{t.days(m.med_days)}</b><span>{t.insights.medDays}</span></div>
        <div><b>{t.insights.ofAttacks(m.filled_days, m.days)}</b><span>{t.insights.filled}</span></div>
      </div>
    </Card>
  );
}

function Bars({ rows, max, label }: { rows: [string, number][]; max: number; label: (n: number) => string }) {
  return rows.map(([name, n]) => (
    <div key={name} className="hb">
      <span>{name}</span>
      <i style={{ width: `${(n / Math.max(1, max)) * 100}%` }} />
      <em>{label(n)}</em>
    </div>
  ));
}

function Effects({ list }: { list: InsightsData['effectiveness'] }) {
  const best = list[0];
  return (
    <Card>
      <p className="h">
        {best && best.total >= MIN_COUNT ? t.insights.helpedTitle(best.medication, best.helped, best.total) : t.insights.effect}
      </p>
      <p className="hint muted-p">{list.length ? t.insights.effectHint : t.insights.effectEmpty}</p>
      {list.map((e) => (
        <div key={e.medication} className="eff">
          {e.medication}
          <div className="hint">{t.insights.helped(e.helped, e.partial, e.total - e.helped - e.partial)}</div>
        </div>
      ))}
    </Card>
  );
}

function Content({ s }: { s: InsightsData }) {
  const { title, notes } = conclusion(s);
  const parts = PARTS.map((p): [string, number] => [t.insights.parts[p], s.day_parts[p]]);
  return (
    <>
      <header className="concl">
        <h1>{title}</h1>
        {notes.map((n) => <p key={n} className="hint">{n}</p>)}
      </header>
      {s.chronic_hint && <div className="warn" role="note">{t.insights.chronic}</div>}
      <Months months={s.months} />
      {s.courses?.map((c, i) => <CourseCard key={c.medication_id} c={c} i={i} />)}
      <Effects list={s.effectiveness} />
      {s.attacks >= MIN_COUNT && (
        <Card>
          <p className="h">{t.insights.starts}</p>
          <p className="hint muted-p">{t.insights.recent}</p>
          <Bars rows={parts} max={Math.max(...parts.map(([, n]) => n))} label={String} />
        </Card>
      )}
      <Card>
        <p className="h">{t.insights.triggers}</p>
        {s.top_triggers.length ? (
          <>
            <p className="hint muted-p">{t.insights.recent}</p>
            <Bars rows={s.top_triggers.map((x) => [x.title, x.count])} max={s.attacks} label={(n) => t.insights.ofAttacks(n, s.attacks)} />
            <p className="hint" style={{ margin: 0 }}>{t.insights.triggersHint}</p>
          </>
        ) : (
          <p className="hint">{t.insights.triggersEmpty}</p>
        )}
      </Card>
      {s.cycle && <CycleCard c={s.cycle} />}
    </>
  );
}

const isEmpty = (s: InsightsData) => s.months.every((m) => m.pain_days === 0);

export function Insights() {
  const insights = useInsights();
  const nav = useNavigate();
  return (
    <main className="screen with-tabs">
      <Query q={insights}>{(s) => (isEmpty(s) ? <EmptyState text={t.insights.empty} /> : <Content s={s} />)}</Query>
      <Card>
        <button type="button" className="cell" onClick={() => nav('/visit')}>
          <div className="grow">
            {t.insights.visit}
            <div className="hint">{t.insights.visitHint}</div>
          </div>
          <span className="chev" aria-hidden="true">›</span>
        </button>
      </Card>
    </main>
  );
}
