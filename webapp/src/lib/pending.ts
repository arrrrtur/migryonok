// Действия, которые ждут отправки, и дневник вместе с ними. Действие ссылается на приступ и приём по
// id; у созданных на устройстве id временный, отрицательный, и после отправки меняется на настоящий.
// Наложение идемпотентно: действие, которое сервер уже записал, второй раз ничего не добавляет.
import { DateTime } from 'luxon';
import type {
  Attack, AttackInput, AttackPatch, CalendarMonth, IntakeInput, Medication, Relief, Today,
} from '../api/types';
import { painByDay } from './diary';
import { buildAttack, buildIntake, measured, patched } from './localAttack';
import { isOngoing, spanDays } from './span';

export type IntakePatch = { qty?: number; relief?: Relief | null; taken_at?: string };

type Action =
  /** intakes — временные id приёмов из body.intakes по порядку. */
  | { kind: 'create'; id: number; body: AttackInput; intakes: number[] }
  | { kind: 'reading'; attack: number; intensity: number }
  | { kind: 'intake'; id: number; attack: number | null; body: IntakeInput }
  | { kind: 'patch'; attack: number; body: AttackPatch }
  | { kind: 'delete'; attack: number }
  | { kind: 'intake-patch'; intake: number; body: IntakePatch }
  | { kind: 'intake-delete'; intake: number }
  | { kind: 'free' | 'cycle'; date: string; on: boolean };

export type Op = Action & {
  /** UUID действия; у создания, замера и приёма он же client_id для сервера. */
  key: string;
  /** Когда пользователь сделал это, ISO UTC. */
  at: string;
  /** Сервер отклонил действие как неверное: само больше не отправляется. */
  rejected?: boolean;
  /** Сервер записал; ждём свежих данных, чтобы результат не мигнул на экране. */
  sent?: boolean;
};

/** Временный id → id на сервере. */
export type Ids = Record<string, number>;

export const resolveId = (ids: Ids, id: number) => (id < 0 ? ids[id] ?? id : id);

/** Временные id, без которых действие отправить нельзя. */
export function refsOf(op: Op): number[] {
  switch (op.kind) {
    case 'reading':
    case 'patch':
    case 'delete':
      return [op.attack];
    case 'intake':
      return op.attack == null ? [] : [op.attack];
    case 'intake-patch':
    case 'intake-delete':
      return [op.intake];
    default:
      return [];
  }
}

/** Временные id, которые создаёт действие. */
export const createdBy = (op: Op): number[] =>
  op.kind === 'create' ? [op.id, ...op.intakes] : op.kind === 'intake' ? [op.id] : [];

export interface PendingContext {
  tz: string;
  meds: Medication[];
  ids: Ids;
}

const at = (op: Op) => DateTime.fromISO(op.at);

/** Приступы base после действий ops. Удалённых в ответе нет, созданные на устройстве добавлены. */
export function applyToAttacks(base: Attack[], ops: Op[], c: PendingContext): Map<number, Attack> {
  const out = new Map(base.map((a) => [a.id, a]));
  const real = (id: number) => resolveId(c.ids, id);
  const change = (id: number, f: (a: Attack) => Attack) => {
    const a = out.get(real(id));
    if (a) out.set(a.id, f(a));
  };
  const med = (id: number) => c.meds.find((m) => m.id === id);

  for (const op of ops) {
    if (op.rejected) continue;
    switch (op.kind) {
      case 'create': {
        const id = real(op.id);
        if (out.has(id)) break;
        const a = buildAttack(op.body, {
          id, tz: c.tz, at: at(op),
          intakes: (op.body.intakes ?? []).map((i, n) =>
            buildIntake(i, { id: real(op.intakes[n]), attackId: id, med: med(i.medication_id), at: at(op) })),
        });
        out.set(id, a);
        // Идёт не больше одного приступа: у начатого раньше конец становится неизвестен.
        const going = [...out.values()].filter(isOngoing).sort((x, y) => x.started_at.localeCompare(y.started_at));
        for (const x of going.slice(0, -1)) {
          out.set(x.id, { ...x, end_unknown: true, duration_bucket: null, last_date: x.local_date });
        }
        break;
      }
      case 'reading':
        change(op.attack, (a) => measured(a, at(op), op.intensity));
        break;
      case 'patch':
        change(op.attack, (a) => patched(a, op.body, at(op)));
        break;
      case 'delete':
        out.delete(real(op.attack));
        break;
      case 'intake':
        if (op.attack == null) break;
        change(op.attack, (a) => {
          const i = buildIntake(op.body, { id: real(op.id), attackId: a.id, med: med(op.body.medication_id), at: at(op) });
          return a.intakes.some((x) => x.id === i.id) ? a : { ...a, intakes: [...a.intakes, i], seen_at: op.at };
        });
        break;
      case 'intake-patch':
      case 'intake-delete': {
        const id = real(op.intake);
        for (const a of out.values()) {
          if (!a.intakes.some((i) => i.id === id)) continue;
          out.set(a.id, {
            ...a,
            intakes: op.kind === 'intake-delete'
              ? a.intakes.filter((i) => i.id !== id)
              : a.intakes.map((i) => (i.id === id ? { ...i, ...op.body } : i)),
          });
        }
        break;
      }
      case 'free':
      case 'cycle':
        break;
    }
  }
  return out;
}

const unique = (list: (Attack | null | undefined)[]) => [...new Map(list.flatMap((a) => (a ? [[a.id, a] as const] : []))).values()];

/** Главная после действий ops. */
export function applyToToday(d: Today, ops: Op[], c: PendingContext, today: string): Today {
  if (!ops.some((o) => !o.rejected)) return d;
  const base = unique([d.active_attack, d.unfinished_attack, d.last_attack]);
  const list = [...applyToAttacks(base, ops, c).values()].sort((a, b) => b.started_at.localeCompare(a.started_at));
  const active = list.find(isOngoing) ?? null;
  const dismissed = new Set(ops.flatMap((o) => (o.kind === 'patch' && o.body.end_dismissed ? [resolveId(c.ids, o.attack)] : [])));
  // Старый приступ без конца, о котором сервер не спрашивает, не должен всплыть с вопросом.
  const silent = (a: Attack) => a.id === d.last_attack?.id && a.id !== d.unfinished_attack?.id && a.id !== d.active_attack?.id;
  const pain = painByDay(list, today);
  const markedFree = ops.some((o) => o.kind === 'free' && o.on && o.date === today && !o.sent && !o.rejected);
  return {
    ...d,
    streak: pain.has(today) ? 0 : markedFree ? d.streak + 1 : d.streak,
    week: d.week.map((w) => {
      const v = pain.get(w.date);
      if (v != null) return { ...w, had_pain: true, pain_free: false, max_intensity: Math.max(v, w.max_intensity ?? 0) };
      const mark = ops.findLast((o) => o.kind === 'free' && o.date === w.date && !o.rejected) as { on: boolean } | undefined;
      return mark && !w.had_pain ? { ...w, pain_free: mark.on } : w;
    }),
    active_attack: active,
    // Предыдущий приступ устройству неизвестен: удалённый последний скрывает сама главная.
    last_attack: list[0] ?? d.last_attack,
    unfinished_attack: active ? null : list.find((a) => a.end_unknown && !dismissed.has(a.id) && !silent(a)) ?? null,
  };
}

/** Месяц календаря после действий ops. Итоги месяца остаются как на сервере до отправки. */
export function applyToCalendar(cal: CalendarMonth, ops: Op[], c: PendingContext, today: string): CalendarMonth {
  if (!ops.some((o) => !o.rejected)) return cal;
  const list = [...applyToAttacks(unique(cal.days.flatMap((x) => x.attacks)), ops, c).values()]
    .sort((a, b) => a.started_at.localeCompare(b.started_at));
  const mark = (kind: 'free' | 'cycle', date: string) =>
    ops.findLast((o) => o.kind === kind && !o.rejected && (o as { date: string }).date === date) as { on: boolean } | undefined;
  return {
    ...cal,
    days: cal.days.map((day) => {
      const attacks = list.filter((a) => spanDays(a, today).includes(day.date));
      const pain = attacks.length > 0 || (!!day.had_pain && !day.attacks.length);
      return {
        ...day,
        attacks,
        had_pain: pain,
        max_intensity: attacks.length ? Math.max(...attacks.map((a) => a.intensity)) : day.attacks.length ? null : day.max_intensity,
        pain_free: !pain && (mark('free', day.date)?.on ?? day.pain_free),
        cycle_start: mark('cycle', day.date)?.on ?? day.cycle_start,
      };
    }),
  };
}
