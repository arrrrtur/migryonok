import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import { invalidateDiary, keys, useMe, useMedications, useToday, useTriggers } from '../api/hooks';
import type { Attack, Me, Medication, Today as TodayData, Trigger } from '../api/types';
import { Mascot } from '../components/Mascot';
import { PillIcon } from '../components/PillIcon';
import { Sheet } from '../components/Sheet';
import { Card, Query } from '../components/ui';
import { t } from '../i18n/ru';
import { attackDetails, attackTitle } from '../lib/attackText';
import { clearDraft, draftSummary, useDraft, type Draft } from '../lib/draft';
import { useOutbox, type OutboxItem } from '../lib/outbox';
import { painVar } from '../lib/pain';
import { scheduleUndo, useHiddenAttacks, usePendingUndo } from '../lib/undo';
import { formatDuration, hhmm, inTz, now, nowIn, shortDay } from '../lib/time';
import { haptic } from '../telegram/init';
import { useToast } from '../components/useToast';

function greeting(hour: number, name: string) {
  const g = hour >= 5 && hour < 11 ? 'Доброе утро' : hour < 17 && hour >= 11 ? 'Хорошего дня' : hour >= 17 && hour < 23 ? 'Хорошего вечера' : 'Доброй ночи';
  return name ? `${g}, ${name}!` : `${g}!`;
}

/** Сколько секунд тигрёнок обнимает таблетку после приёма с главной. */
const PILL_MOOD_MS = 3200;

function Hero({ d, me, pill }: { d: TodayData; me: Me; pill: boolean }) {
  const local = nowIn(me.tz);
  const a = d.active_attack;
  return (
    <Card className="hero">
      {a ? (
        // Идёт приступ: тигрёнок как на шкале боли — на круге цвета боли, с той же позой.
        <div className="ring face-ring" style={{ ['--face-bg' as string]: painVar(pill ? 0 : a.intensity) }} aria-hidden="true">
          <Mascot state={pill ? 'pill' : 'calm'} pain={pill ? undefined : a.intensity} />
        </div>
      ) : (
        <Mascot state={d.streak > 0 ? 'happy' : 'calm'} className="ring" />
      )}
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

/** Обезболивающие для шторки: без архива и профилактики. */
function painMeds(meds: Medication[]) {
  return meds.filter((m) => !m.archived && m.kind !== 'preventive');
}

function lastTaken(m: Medication, a: Attack, tz: string) {
  const mine = a.intakes.filter((i) => i.medication_id === m.id).map((i) => hhmm(inTz(i.taken_at, tz)));
  if (mine.length) return t.today.takenToday(mine.join(', '));
  if (!m.last_taken_at) return null;
  const at = inTz(m.last_taken_at, tz);
  const today = nowIn(tz).startOf('day');
  if (at >= today) return t.today.takenToday(hhmm(at));
  if (at >= today.minus({ days: 1 })) return t.today.takenYesterday(hhmm(at));
  return t.today.takenOn(`${at.day} ${t.monthsShort[at.month - 1]}.`);
}

function PillSheet({ a, tz, meds, onClose, onTaken }: {
  a: Attack; tz: string; meds: Medication[]; onClose: () => void; onTaken: (m: Medication) => Promise<void>;
}) {
  const nav = useNavigate();
  const [busy, setBusy] = useState(false);
  return (
    <Sheet title={t.today.pillSheet} onClose={onClose}>
      <p className="hint sheet-hint">{t.today.pillSheetHint(hhmm(nowIn(tz)))}</p>
      <div>
        {meds.map((m, i) => {
          const limit = m.monthly_limit_days;
          return (
            <button key={m.id} type="button" className="med" disabled={busy} onClick={async () => {
              setBusy(true);
              try {
                await onTaken(m);
              } finally {
                setBusy(false);
              }
            }}>
              <PillIcon index={i} />
              <div className="grow">
                {m.name}
                <div className="hint">{[m.dose, lastTaken(m, a, tz)].filter(Boolean).join(' · ')}</div>
              </div>
              {limit != null && <span className="hint num">{t.kit.daysOf(m.days_this_month, limit)}</span>}
              {limit != null && (
                <div className="usage" aria-hidden="true">
                  <i style={{ width: `${Math.min(100, (m.days_this_month / limit) * 100)}%`, background: `var(--mg-pill-${i % 5})` }} />
                </div>
              )}
            </button>
          );
        })}
      </div>
      <button type="button" className="btn link sheet-link" onClick={() => nav('/kit/new')}>{t.today.addToKit}</button>
      <button type="button" className="btn ghost" onClick={onClose}>{t.common.cancel}</button>
    </Sheet>
  );
}

function Active({ a, tz, meds, onTook }: { a: Attack; tz: string; meds: Medication[]; onTook: (m: Medication) => void }) {
  const nav = useNavigate();
  const qc = useQueryClient();
  const [, tick] = useState(0);
  const [sheet, setSheet] = useState(false);
  const closeSheet = useCallback(() => setSheet(false), []);
  useEffect(() => {
    const id = setInterval(() => tick((n) => n + 1), 60_000);
    return () => clearInterval(id);
  }, []);
  const end = async () => {
    await api.updateAttack(a.id, { end: true });
    haptic.success();
    await invalidateDiary(qc);
  };
  const pain = painMeds(meds);
  const openSheet = () => {
    if (pain.length === 0) nav('/kit/new');
    else setSheet(true);
  };
  const take = async (m: Medication) => {
    await api.addIntake(a.id, { medication_id: m.id });
    haptic.success();
    setSheet(false);
    onTook(m);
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
      {a.intakes.map((i) => {
        const at = inTz(i.taken_at, tz);
        const idx = pain.findIndex((m) => m.id === i.medication_id);
        return (
          <div key={i.id} className="taken">
            <PillIcon index={Math.max(0, idx)} />
            <div className="grow">
              {t.today.takenLine(i.medication_name, i.dose, hhmm(at))}
              {now().diff(at).as('hours') < 2 && <div className="hint">{t.today.askAt(hhmm(at.plus({ hours: 2 })))}</div>}
            </div>
          </div>
        );
      })}
      <div className="row actions">
        <button type="button" className="btn ghost grow" onClick={() => nav(`/quiet/${a.id}`)}>{t.today.openQuiet}</button>
        <button type="button" className="btn ghost grow" onClick={openSheet}>{t.today.tookPill}</button>
        <button type="button" className="btn ghost grow" onClick={() => void end()}>{t.today.finished}</button>
      </div>
      {sheet && <PillSheet a={a} tz={tz} meds={pain} onClose={closeSheet} onTaken={take} />}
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
  const { count, limit, warning } = d.pill_days;
  const month = t.monthsIn[nowIn(tz).month - 1];
  return (
    <Card>
      {warning && <div className="warn" role="note">{t.calendar.warn(warning.days, month, warning.limit)}</div>}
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

/** «Запись не сохранена»: незаконченная запись из черновика — дописать или удалить. */
function DraftCard({ d, tz, meds }: { d: Draft; tz: string; meds: Medication[] }) {
  const nav = useNavigate();
  return (
    <Card className="drafted">
      <Mascot pain={d.form.intensity} still className="mini-t" />
      <div className="grow">
        <p className="h">{t.draft.title}</p>
        <p className="hint drafted-text">{draftSummary(d, tz, meds)}. {t.draft.closedEarly}</p>
        <div className="row drafted-actions">
          <button type="button" className="btn grow" onClick={() => nav('/record?draft=1')}>{t.draft.resume}</button>
          <button type="button" className="btn ghost grow" onClick={() => {
            haptic.selection();
            scheduleUndo({ key: 'draft', text: t.undo.draftDeleted, commit: clearDraft });
          }}>
            {t.draft.remove}
          </button>
        </div>
      </div>
    </Card>
  );
}

/** «Нет сети»: записи ждут отправки в очереди на телефоне. */
function OfflineCard({ items, tz }: { items: OutboxItem[]; tz: string }) {
  let text = t.offline.many(items.length);
  if (items.length === 1) {
    const at = inTz(items[0].body.started_at ?? items[0].queued_at, tz);
    const today = nowIn(tz);
    const when = at.hasSame(today, 'day') ? `в ${hhmm(at)}` : `${at.day} ${t.monthsShort[at.month - 1]}. в ${hhmm(at)}`;
    text = t.offline.one(when);
  }
  return (
    <Card className="drafted">
      <span className="sync" aria-hidden="true" />
      <div className="grow">
        <p className="h">{t.offline.title}</p>
        <p className="hint drafted-text">{text}</p>
      </div>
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
  const meds = useMedications();
  const [toast, showToast] = useToast();
  const draft = useDraft();
  const outbox = useOutbox();
  const pending = usePendingUndo();
  const hidden = useHiddenAttacks();
  const [pill, setPill] = useState(false);
  const pillTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => () => {
    if (pillTimer.current) clearTimeout(pillTimer.current);
  }, []);
  const onTook = (m: Medication) => {
    const at = nowIn(me.data?.tz ?? 'utc');
    showToast(t.today.tookToast(m.name, hhmm(at), hhmm(at.plus({ hours: 2 }))));
    setPill(true);
    if (pillTimer.current) clearTimeout(pillTimer.current);
    pillTimer.current = setTimeout(() => setPill(false), PILL_MOOD_MS);
  };
  return (
    <main className="screen with-tabs">
      <Query q={today}>
        {(d) => (
          <>
            {me.data && draft && pending?.key !== 'draft' && (
              <DraftCard d={draft} tz={me.data.tz} meds={meds.data ?? []} />
            )}
            {me.data && outbox.length > 0 && <OfflineCard items={outbox} tz={me.data.tz} />}
            {me.data && <TzPrompt me={me.data} />}
            {me.data && <Hero d={d} me={me.data} pill={pill} />}
            {d.active_attack && !hidden.has(d.active_attack.id) && me.data && (
              <Active a={d.active_attack} tz={me.data.tz} meds={meds.data ?? []} onTook={onTook} />
            )}
            <button type="button" className="big" onClick={() => nav('/record')}>
              <svg width="22" height="22" viewBox="0 0 24 24" fill="none" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true">
                <path d="M12 5v14M5 12h14" />
              </svg>
              {t.today.hurtsNow}
            </button>
            {me.data && <Week d={d} tz={me.data.tz} />}
            {me.data && <Pills d={d} tz={me.data.tz} />}
            {!(d.last_attack && hidden.has(d.last_attack.id)) && (
              <Last a={d.last_attack} triggers={triggers.data ?? []} />
            )}
            {toast}
          </>
        )}
      </Query>
    </main>
  );
}
