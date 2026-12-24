import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api, sessionExpired } from '../api/client';
import { diary } from '../api/diary';
import { refreshDiary, keys, useMe, useMedications, useToday, useTriggers } from '../api/hooks';
import type { Attack, Me, Medication, Today as TodayData, Trigger } from '../api/types';
import { Mascot } from '../components/Mascot';
import { PillSheet } from '../components/PillSheet';
import { Card, Query } from '../components/ui';
import { Unfinished } from '../components/Unfinished';
import { t } from '../i18n/ru';
import { attackDetails, attackTitle } from '../lib/attackText';
import { clearDraft, draftSummary, useDraft, type Draft } from '../lib/draft';
import { dropOp, useOutbox, waitingOps, type CreateOp } from '../lib/outbox';
import type { Op } from '../lib/pending';
import { painMeds } from '../lib/meds';
import { painStyle } from '../lib/pain';
import { scheduleUndo, useHiddenAttacks, usePendingUndo } from '../lib/undo';
import { hhmm, inTz, nowIn, shortDay } from '../lib/time';
import { haptic } from '../telegram/init';
import { useToast } from '../components/useToast';
import { Live } from './Live';

function greeting(hour: number, name: string) {
  const g = hour >= 5 && hour < 11 ? 'Доброе утро' : hour < 17 && hour >= 11 ? 'Хорошего дня' : hour >= 17 && hour < 23 ? 'Хорошего вечера' : 'Доброй ночи';
  return name ? `${g}, ${name}!` : `${g}!`;
}

/** Сколько секунд тигрёнок обнимает таблетку после приёма с главной. */
const PILL_MOOD_MS = 3200;

function Hero({ d, me, pill, onMarkFree }: { d: TodayData; me: Me; pill: boolean; onMarkFree: () => Promise<void> }) {
  const local = nowIn(me.tz);
  const [marking, setMarking] = useState(false);
  const painToday = d.week.some((w) => w.date === local.toISODate() && w.had_pain);
  // Серии нет и за сегодня ничего не известно: вместо «0 дней» — вопрос о дне.
  const ask = d.streak === 0 && !painToday;
  return (
    <Card className="hero">
      <Mascot state={pill ? 'pill' : d.streak > 0 ? 'happy' : 'calm'} className="ring" />
      <div>
        <p className="h">{ask ? t.today.howToday : d.streak === 0 ? t.today.painToday : t.today.streak(d.streak)}</p>
        <p className="hint muted-p">
          {ask && t.today.howTodayHint + ' '}
          {d.best_streak_month > 0 && t.today.bestStreak(t.monthsIn[local.month - 1], d.best_streak_month) + ' '}
          {greeting(local.hour, me.first_name)}
        </p>
        {ask && (
          <button type="button" className="btn ghost" disabled={marking} onClick={async () => {
            setMarking(true);
            await onMarkFree();
            setMarking(false);
          }}>
            {t.today.markToday}
          </button>
        )}
      </div>
    </Card>
  );
}

function Week({ d, tz }: { d: TodayData; tz: string }) {
  const todayStr = nowIn(tz).toISODate()!;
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
          const state = v != null ? 'p' : w.had_pain ? 'u' : w.pain_free ? 'f' : w.date <= todayStr ? 'n' : '';
          const says = { p: String(v), u: t.today.hadPain, f: t.today.painFree, n: t.today.noData, '': '' }[state];
          return (
            <div key={w.date}>
              {t.weekdaysShort[i]}
              <b className={`${state} ${w.date === todayStr ? 'today' : ''}`}
                style={v != null ? painStyle(v) : undefined}
                aria-label={`${t.weekdaysShort[i]} ${day}${says && `, ${says}`}`}>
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
          <span className="dot" style={painStyle(a.intensity)}>{a.intensity}</span>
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

/** «Запись не принята»: сервер отклонил запись из очереди, данные остались на телефоне. */
function RejectedRecord({ item, tz }: { item: CreateOp; tz: string }) {
  const nav = useNavigate();
  return (
    <Card className="drafted">
      <Mascot pain={item.body.intensity} still className="mini-t" />
      <div className="grow">
        <p className="h">{t.rejected.title}</p>
        <p className="hint drafted-text">{t.rejected.text(whenOf(item, tz))}</p>
        <div className="row drafted-actions">
          <button type="button" className="btn grow" onClick={() => nav(`/record?outbox=${item.key}`)}>{t.rejected.fix}</button>
          <button type="button" className="btn ghost grow" onClick={() => {
            haptic.selection();
            scheduleUndo({
              key: `outbox:${item.key}`, text: t.undo.recordDeleted, commit: () => dropOp(item.key),
            });
          }}>
            {t.common.delete}
          </button>
        </div>
      </div>
    </Card>
  );
}

/** Когда начался приступ записи из очереди: «в 14:20» или «4 дек. в 14:20». */
function whenOf(item: Op, tz: string) {
  const at = inTz((item.kind === 'create' && item.body.started_at) || item.at, tz);
  return at.hasSame(nowIn(tz), 'day') ? `в ${hhmm(at)}` : `${at.day} ${t.monthsShort[at.month - 1]}. в ${hhmm(at)}`;
}

/** «Отметка не принята»: замер, приём или правка, которые сервер отклонил. */
function RejectedMark({ item, tz }: { item: Op; tz: string }) {
  return (
    <Card className="stack">
      <p className="h">{t.rejected.markTitle}</p>
      <p className="hint muted-p">{t.rejected.mark(t.rejected.what[item.kind], whenOf(item, tz))}</p>
      <button type="button" className="btn ghost" onClick={() => {
        haptic.selection();
        dropOp(item.key);
      }}>
        {t.rejected.ok}
      </button>
    </Card>
  );
}

/** «Нет связи»: действия ждут отправки в очереди на телефоне. */
function OfflineCard({ items, tz }: { items: Op[]; tz: string }) {
  const only = items.length === 1 ? items[0] : null;
  const text = sessionExpired ? t.offline.expired
    : only?.kind === 'create' ? t.offline.one(whenOf(only, tz)) : t.offline.many(items.length);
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
  const pending = usePendingUndo();
  const outbox = useOutbox();
  const waiting = waitingOps(outbox);
  const rejected = outbox.ops.filter((i) => i.rejected && pending?.key !== `outbox:${i.key}`);
  const hidden = useHiddenAttacks();
  const [pill, setPill] = useState(false);
  const pillTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => () => {
    if (pillTimer.current) clearTimeout(pillTimer.current);
  }, []);
  const hugPill = () => {
    setPill(true);
    if (pillTimer.current) clearTimeout(pillTimer.current);
    pillTimer.current = setTimeout(() => setPill(false), PILL_MOOD_MS);
  };
  const onTook = (m: Medication) => {
    const at = nowIn(me.data?.tz ?? 'utc');
    showToast(t.today.tookToast(m.name, hhmm(at), hhmm(at.plus({ hours: 2 }))));
    hugPill();
  };

  // Лекарство без приступа.
  const [sheet, setSheet] = useState(false);
  const closeSheet = useCallback(() => setSheet(false), []);
  const openPills = () => {
    if (painMeds(meds.data ?? []).length === 0) nav('/kit/new');
    else setSheet(true);
  };
  const takeLoose = async (m: Medication) => {
    const fail = () => showToast(t.common.saveError);
    try {
      const i = await diary.addIntake(null, m.id);
      haptic.success();
      setSheet(false);
      hugPill();
      // Приём уже записан: если приложение закроют, он останется. «Отменить» его удаляет.
      scheduleUndo({
        key: `intake:${i.id}`, text: t.undo.tookLoose(m.name, hhmm(inTz(i.taken_at, me.data!.tz))), commit: () => {},
        undo: () => void diary.deleteIntake(i.id).then(() => refreshDiary(), fail),
      });
      await refreshDiary();
    } catch {
      fail();
    }
  };
  const markFree = async () => {
    try {
      await diary.setPainFree(nowIn(me.data?.tz ?? 'utc').toISODate()!, true);
      haptic.success();
      await refreshDiary();
    } catch {
      showToast(t.common.saveError);
    }
  };
  return (
    <main className="screen with-tabs">
      <Query q={today} stale={!waiting.length}>
        {(d) => {
          const live = d.active_attack && !hidden.has(d.active_attack.id) ? d.active_attack : null;
          return (
          <>
            {me.data && draft && pending?.key !== 'draft' && (
              <DraftCard d={draft} tz={me.data.tz} meds={meds.data ?? []} />
            )}
            {me.data && rejected.map((i) => (i.kind === 'create'
              ? <RejectedRecord key={i.key} item={i} tz={me.data!.tz} />
              : <RejectedMark key={i.key} item={i} tz={me.data!.tz} />))}
            {me.data && waiting.length > 0 && <OfflineCard items={waiting} tz={me.data.tz} />}
            {me.data && <TzPrompt me={me.data} />}
            {me.data && live && (
              <Live a={live} tz={me.data.tz} meds={meds.data ?? []} pill={pill} onTook={onTook} notify={showToast} />
            )}
            {me.data && !live && (
              <>
                {d.unfinished_attack && !hidden.has(d.unfinished_attack.id) && (
                  <Unfinished key={d.unfinished_attack.id} a={d.unfinished_attack} tz={me.data.tz}
                    onError={() => showToast(t.common.saveError)} />
                )}
                <Hero d={d} me={me.data} pill={pill} onMarkFree={markFree} />
                <button type="button" className="big" onClick={() => nav('/record')}>
                  <svg width="22" height="22" viewBox="0 0 24 24" fill="none" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true">
                    <path d="M12 5v14M5 12h14" />
                  </svg>
                  {t.today.hurtsNow}
                </button>
                <button type="button" className="btn ghost loose" onClick={openPills}>{t.today.tookMed}</button>
                <Week d={d} tz={me.data.tz} />
                <Pills d={d} tz={me.data.tz} />
                {!(d.last_attack && hidden.has(d.last_attack.id)) && (
                  <Last a={d.last_attack} triggers={triggers.data ?? []} />
                )}
                {sheet && <PillSheet a={null} tz={me.data.tz} meds={painMeds(meds.data ?? [])} onClose={closeSheet} onTaken={takeLoose} />}
              </>
            )}
            {toast}
          </>
          );
        }}
      </Query>
    </main>
  );
}
