import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import { invalidateDiary, keys, useMe, useToday, useTriggers } from '../api/hooks';
import type { Attack, Me, Today as TodayData, Trigger } from '../api/types';
import { Mascot } from '../components/Mascot';
import { Card, Query } from '../components/ui';
import { t } from '../i18n/ru';
import { attackDetails, attackTitle } from '../lib/attackText';
import { painVar } from '../lib/pain';
import { formatDuration, inTz, now, nowIn, shortDay } from '../lib/time';
import { haptic } from '../telegram/init';

function greeting(hour: number, name: string) {
  const g = hour >= 5 && hour < 11 ? 'Доброе утро' : hour < 17 && hour >= 11 ? 'Хорошего дня' : hour >= 17 && hour < 23 ? 'Хорошего вечера' : 'Доброй ночи';
  return name ? `${g}, ${name}!` : `${g}!`;
}

function Hero({ d, me }: { d: TodayData; me: Me }) {
  const local = nowIn(me.tz);
  return (
    <Card className="hero">
      <Mascot state={d.streak > 0 ? 'happy' : 'calm'} className="ring" />
      <div>
        <p className="h">{t.today.streak(d.streak)}</p>
        <p className="hint muted-p">
          {d.best_streak_month > 0 && t.today.bestStreak(t.monthsIn[local.month - 1], d.best_streak_month) + ' '}
          {greeting(local.hour, me.first_name)}
        </p>
      </div>
    </Card>
  );
}

function Active({ a, tz }: { a: Attack; tz: string }) {
  const nav = useNavigate();
  const qc = useQueryClient();
  const [, tick] = useState(0);
  useEffect(() => {
    const id = setInterval(() => tick((n) => n + 1), 60_000);
    return () => clearInterval(id);
  }, []);
  const end = async () => {
    await api.updateAttack(a.id, { end: true });
    haptic.success();
    await invalidateDiary(qc);
  };
  return (
    <Card className="active">
      <div className="row">
        <span className="dot" style={{ background: painVar(a.intensity) }}>{a.intensity}</span>
        <div className="grow">
          <b>{t.today.active}</b>
          <div className="hint">{t.today.activeFor(formatDuration(now().diff(inTz(a.started_at, tz)).toMillis()))}</div>
        </div>
      </div>
      <div className="row" style={{ marginTop: 10 }}>
        <button type="button" className="btn ghost grow" onClick={() => nav(`/quiet/${a.id}`)}>{t.today.openQuiet}</button>
        <button type="button" className="btn ghost grow" onClick={() => void end()}>{t.today.finished}</button>
      </div>
    </Card>
  );
}

function Week({ d, tz }: { d: TodayData; tz: string }) {
  const todayStr = nowIn(tz).toISODate();
  const first = inTz(d.week[0].date + 'T12:00:00Z', 'utc');
  const last = inTz(d.week[6].date + 'T12:00:00Z', 'utc');
  const range = first.month === last.month
    ? `${first.day}–${last.day} ${t.monthsShort[last.month - 1]}.`
    : `${first.day} ${t.monthsShort[first.month - 1]}. – ${last.day} ${t.monthsShort[last.month - 1]}.`;
  return (
    <Card>
      <div className="row"><p className="h grow">{t.today.week}</p><span className="hint">{range}</span></div>
      <div className="week">
        {d.week.map((w, i) => {
          const v = w.max_intensity;
          const day = Number(w.date.slice(8));
          return (
            <div key={w.date}>
              {t.weekdaysShort[i]}
              <b className={`${v != null ? 'p' : ''} ${w.date === todayStr ? 'today' : ''}`}
                style={v != null ? { background: painVar(v) } : undefined}
                aria-label={`${t.weekdaysShort[i]} ${day}${v != null ? `, ${v}` : ''}`}>
                {day}
              </b>
            </div>
          );
        })}
      </div>
    </Card>
  );
}

function Pills({ d, tz }: { d: TodayData; tz: string }) {
  const { count, limit } = d.pill_days;
  const month = t.monthsIn[nowIn(tz).month - 1];
  return (
    <Card>
      <div className="row"><p className="h grow">{t.today.pillDays}</p><b className="num">{t.today.pillOf(count, limit)}</b></div>
      <div className="segs" role="img" aria-label={t.today.pillOf(count, limit)}>
        {Array.from({ length: limit }, (_, i) => <i key={i} className={i < count ? 'on' : ''} />)}
      </div>
      <div className="hint">{t.today.pillHint(month)}</div>
    </Card>
  );
}

function Last({ a, triggers }: { a: Attack | null; triggers: Trigger[] }) {
  const nav = useNavigate();
  return (
    <Card>
      <div className="row">
        <p className="h grow">{t.today.lastAttack}</p>
        {a && <span className="hint">{shortDay(a.local_date)}</span>}
      </div>
      {a ? (
        <button type="button" className="cell" onClick={() => nav(`/record/${a.id}`)}>
          <span className="dot" style={{ background: painVar(a.intensity) }}>{a.intensity}</span>
          <div className="grow">
            {attackTitle(a)}
            <div className="hint">{attackDetails(a, triggers)}</div>
          </div>
        </button>
      ) : (
        <p className="hint" style={{ margin: '8px 0 0' }}>{t.today.noAttacks}</p>
      )}
    </Card>
  );
}

function TzPrompt({ me }: { me: Me }) {
  const qc = useQueryClient();
  if (!me.tz_mismatch || !me.device_tz) return null;
  return (
    <Card>
      <p style={{ margin: '0 0 10px' }}>{t.settings.tzMismatch(me.device_tz)}</p>
      <button type="button" className="btn ghost" onClick={async () => {
        await api.setTimezone(me.device_tz!);
        await qc.invalidateQueries();
        qc.setQueryData(keys.me, { ...me, tz: me.device_tz!, tz_mismatch: false });
      }}>
        {t.settings.tzAccept}
      </button>
    </Card>
  );
}

export function Today() {
  const nav = useNavigate();
  const me = useMe();
  const today = useToday();
  const triggers = useTriggers();
  return (
    <main className="screen with-tabs">
      <Query q={today}>
        {(d) => (
          <>
            {me.data && <TzPrompt me={me.data} />}
            {me.data && <Hero d={d} me={me.data} />}
            {d.active_attack && me.data && <Active a={d.active_attack} tz={me.data.tz} />}
            <button type="button" className="big" onClick={() => nav('/record')}>
              <svg width="22" height="22" viewBox="0 0 24 24" fill="none" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true">
                <path d="M12 5v14M5 12h14" />
              </svg>
              {t.today.hurtsNow}
            </button>
            {me.data && <Week d={d} tz={me.data.tz} />}
            {me.data && <Pills d={d} tz={me.data.tz} />}
            <Last a={d.last_attack} triggers={triggers.data ?? []} />
          </>
        )}
      </Query>
    </main>
  );
}
