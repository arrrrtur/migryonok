import { useState } from 'react';
import { useNavigate } from 'react-router';
import { DateTime } from 'luxon';
import { diary } from '../api/diary';
import { useCalendar, useDiaryMutation, useMe, useTriggers } from '../api/hooks';
import type { CalendarDay, CalendarMonth, Trigger } from '../api/types';
import { Mascot } from '../components/Mascot';
import { Card, Query } from '../components/ui';
import { t } from '../i18n/ru';
import { attackDetails, attackTitle } from '../lib/attackText';
import { dayFactorsText } from '../lib/checkin';
import { painStyle } from '../lib/pain';
import { longDay, nowIn } from '../lib/time';
import { useToast } from '../components/useToast';
import { useHiddenAttacks } from '../lib/undo';
import { haptic } from '../telegram/init';

/** Состояние дня без приступов: без боли, «болела» без приступа или без отметок (до сегодня). */
type DayState = 'free' | 'pain' | 'none' | 'future';

/** Что стоит в клетке дня без записанной силы. */
const MARKS = { free: '✓', pain: '•', none: '?' };

function dayState(day: CalendarDay, today: string): DayState {
  if (day.pain_free) return 'free';
  if (day.had_pain) return 'pain';
  return day.date <= today ? 'none' : 'future';
}

/** «3 ноября» */
function dayLabel(date: string) {
  const d = DateTime.fromISO(date);
  return `${d.day} ${t.monthsGen[d.month - 1]}`;
}

/** Карточка дня без приступов: тигрёнок спрашивает, как было, «Не болело» — одним касанием. */
function EmptyDayCard({ day, today }: { day: CalendarDay; today: string }) {
  const nav = useNavigate();
  const [toast, showToast] = useToast();
  const mark = useDiaryMutation((on: boolean) => diary.setPainFree(day.date, on));
  const factors = dayFactorsText(day);
  const state = dayState(day, today);
  const add = () => nav(`/record?date=${day.date}`);
  const set = (on: boolean) => {
    haptic.selection();
    mark.mutate(on, {
      onSuccess: () => on && showToast(t.calendar.markedFree(dayLabel(day.date))),
      onError: () => showToast(t.common.saveError),
    });
  };
  const hint = { free: t.calendar.freeHint, pain: t.calendar.hadPainHint, none: t.calendar.noDataHint, future: null }[state];
  return (
    <Card className="dayc">
      {state !== 'future' && <Mascot pain={state === 'free' ? 0 : 3} still />}
      <div className="grow">
        <b>{state === 'free' ? t.calendar.freeTitle(longDay(day.date)) : longDay(day.date)}</b>
        {hint && <div className="hint">{hint}</div>}
        {factors && <div className="hint">{factors}</div>}
        <div className="dayrow">
          {state === 'none' && (
            <button type="button" className="btn" disabled={mark.isPending} onClick={() => set(true)}>{t.calendar.markFree}</button>
          )}
          {state === 'free' && (
            <button type="button" className="btn ghost" disabled={mark.isPending} onClick={() => set(false)}>{t.calendar.unmarkFree}</button>
          )}
          <button type="button" className="btn ghost" onClick={add}>
            {state === 'pain' ? t.calendar.addAttack : t.calendar.hadAttack}
          </button>
        </div>
      </div>
      {toast}
    </Card>
  );
}

function DayCard({ day: full, today, triggers }: { day: CalendarDay; today: string; triggers: Trigger[] }) {
  const nav = useNavigate();
  // Приступ, удалённый с «Отменить», скрыт сразу, не дожидаясь сервера.
  const hidden = useHiddenAttacks();
  const day = { ...full, attacks: full.attacks.filter((a) => !hidden.has(a.id)) };
  const factors = dayFactorsText(day);
  if (!day.attacks.length) return <EmptyDayCard key={day.date} day={day} today={today} />;
  return (
    <Card>
      {day.attacks.map((a) => (
        <button key={a.id} type="button" className="cell" onClick={() => nav(`/record/${a.id}`)}>
          <span className="dot" style={painStyle(a.intensity)}>{a.intensity}</span>
          <div className="grow">
            <b>{longDay(day.date)}</b>
            <div>{attackTitle(a)}</div>
            <div className="hint">{attackDetails(a, triggers, { prefix: true })}</div>
          </div>
        </button>
      ))}
      {factors && <div className="hint" style={{ marginTop: 8 }}>{factors}</div>}
    </Card>
  );
}

/** «Месячные начались <день>»: ставит или снимает отметку на выбранный день (не позже сегодня). */
function CycleCard({ day, today }: { day: CalendarDay; today: string }) {
  const [toast, showToast] = useToast();
  const mark = useDiaryMutation((on: boolean) => diary.setCycleStart(day.date, on));
  const label = dayLabel(day.date);
  const on = day.cycle_start;
  return (
    <Card>
      <div className="row">
        <div className="grow">{t.cycle.started(day.date === today ? t.cycle.today(label) : label)}</div>
        <button type="button" className={`chip${on ? ' on' : ''}`} aria-pressed={on} disabled={mark.isPending}
          onClick={() => {
            haptic.selection();
            mark.mutate(!on, { onError: () => showToast(t.common.saveError) });
          }}>
          {on ? t.cycle.marked : t.cycle.mark}
        </button>
      </div>
      <p className="hint" style={{ margin: '8px 0 0' }}>{t.cycle.markHint}</p>
      {toast}
    </Card>
  );
}

function Month({ cal, today, sel, onSelect, triggers, trackCycle }: {
  cal: CalendarMonth; today: string; sel: string | null; onSelect: (d: string) => void; triggers: Trigger[];
  trackCycle: boolean;
}) {
  const first = DateTime.fromISO(cal.month + '-01');
  const offset = first.weekday - 1;
  const selected = cal.days.find((d) => d.date === sel) ?? null;
  const s = cal.summary;
  const monthIn = t.monthsIn[first.month - 1];
  return (
    <>
      <div className="cal" role="grid" aria-label={`${t.monthsNom[first.month - 1]} ${first.year}`}>
        {t.calendar.weekdays.map((d) => <span key={d} className="wd">{d}</span>)}
        {Array.from({ length: offset }, (_, i) => <span key={`e${i}`} />)}
        {cal.days.map((d) => {
          const v = d.max_intensity;
          const n = Number(d.date.slice(8));
          const st = d.attacks.length ? null : dayState(d, today);
          const mark = st === 'future' ? null : st;
          return (
            <button key={d.date} type="button"
              className={[v != null && 'p', d.date === sel && 'sel', d.date === today && 'today', mark && `d-${mark}`, d.cycle_start && 'cy'].filter(Boolean).join(' ')}
              style={v != null ? painStyle(v) : undefined}
              aria-label={t.calendar.dayAria(`${n} ${t.monthsGen[first.month - 1]}`, v, d.cycle_start, mark, d.had_med)}
              aria-pressed={d.date === sel}
              onClick={() => {
                haptic.selection();
                onSelect(d.date);
              }}>
              <em>{n}</em>
              {v != null ? <b>{v}</b> : mark && <b>{MARKS[mark]}</b>}
              {d.had_med && <u />}
            </button>
          );
        })}
      </div>
      <div className="legend" aria-hidden="true">
        <span><i style={painStyle(6)}>6</i>{t.calendar.legendPain}</span>
        <span><i className="free-l">{MARKS.free}</i>{t.calendar.legendFree}</span>
        <span><i className="none-l">{MARKS.none}</i>{t.calendar.legendNone}</span>
        <span><i className="med-l" />{t.calendar.legendMed}</span>
        {trackCycle && <span><i className="cy-dot" />{t.calendar.legendCycle}</span>}
      </div>
      {s.days != null && s.filled_days != null && s.filled_days < s.days && (
        <p className="hint cal-fill">{t.calendar.filled(s.filled_days, s.days)}</p>
      )}
      <div className="cal-after">
        {selected && <DayCard day={selected} today={today} triggers={triggers} />}
        {trackCycle && selected && selected.date <= today && <CycleCard key={selected.date} day={selected} today={today} />}
        <Card className="stats">
          <div><b>{s.pain_days}</b><span>{t.calendar.painDays}</span></div>
          <div><b>{s.avg_intensity != null ? s.avg_intensity.toLocaleString('ru-RU') : '—'}</b><span>{t.calendar.avg}</span></div>
          <div><b>{s.med_days}</b><span>{t.calendar.medDays}</span></div>
        </Card>
        {s.warning && (
          <div className="warn" role="note">{t.calendar.warn(s.warning.days, monthIn, s.warning.limit)}</div>
        )}
      </div>
    </>
  );
}

export function Calendar() {
  const me = useMe();
  const tz = me.data?.tz ?? 'UTC';
  const local = nowIn(tz);
  const today = local.toISODate()!;
  const [month, setMonth] = useState(local.toFormat('yyyy-MM'));
  const [sel, setSel] = useState<string | null>(today);
  const cal = useCalendar(month);
  const triggers = useTriggers();
  const m = DateTime.fromISO(month + '-01');
  const shift = (n: number) => {
    const next = m.plus({ months: n });
    setMonth(next.toFormat('yyyy-MM'));
    setSel(next.hasSame(local, 'month') ? today : null);
  };
  const isCurrent = m.hasSame(local, 'month');
  return (
    <main className="screen with-tabs">
      <Card>
        <div className="mhead">
          <button type="button" aria-label={t.calendar.prev} onClick={() => shift(-1)}>‹</button>
          <p className="h">{t.monthsNom[m.month - 1]} {m.year}</p>
          <button type="button" aria-label={t.calendar.next} disabled={isCurrent} onClick={() => shift(1)}>›</button>
        </div>
        <Query q={cal}>
          {(c) => <Month cal={c} today={today} sel={sel} onSelect={setSel} triggers={triggers.data ?? []}
            trackCycle={!!me.data?.track_cycle} />}
        </Query>
      </Card>
    </main>
  );
}
