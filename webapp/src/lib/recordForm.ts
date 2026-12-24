// Состояние формы записи приступа и перевод его в запрос. Время в форме — «на часах» в зоне
// пользователя (yyyy-MM-ddTHH:mm), в запросе — UTC.
import { DateTime } from 'luxon';
import type {
  Attack, AttackInput, AuraDuration, AuraTiming, AuraType, Character, DurationBucket, Impact, IntakeInput, Radiate,
  SidePattern, Symptom, Zone,
} from '../api/types';
import { newClientId } from './id';
import { isOngoing } from './span';
import { fromLocalInput, now, toLocalInput } from './time';

/** Один приём лекарства: своя строка, своё время и количество. */
export interface MedLine {
  /** UUID строки: он же client_id приёма, повтор сохранения не создаёт второй приём. */
  key: string;
  med: number;
  qty: number;
  /** Локальное время приёма yyyy-MM-ddTHH:mm. */
  at: string;
  /** id уже сохранённого приёма. */
  intakeId?: number;
}

export interface FormState {
  intensity: number;
  zones: Zone[];
  side: SidePattern | null;
  radiates: Radiate[];
  character: Character[];
  triggers: number[];
  symptoms: string[];
  impact: Impact | null;
  auraTypes: AuraType[];
  auraDuration: AuraDuration | null;
  auraTiming: AuraTiming | null;
  /** null — длительность неизвестна: приступ вытеснен новым или его забыли закрыть. */
  bucket: DurationBucket | null;
  /** Локальное время начала yyyy-MM-ddTHH:mm в зоне пользователя. */
  start: string;
  /** Локальное время конца; null — не указано. */
  end: string | null;
  stillHurts: boolean;
  meds: MedLine[];
  note: string;
}

const LOCAL = "yyyy-MM-dd'T'HH:mm";
export const nowLocalInput = (tz: string) => toLocalInput(now().toISO()!, tz);

/** Пустая форма; pastDate — запись задним числом из календаря: 12:00 того дня, «1–4 ч». */
export function emptyForm(tz: string, pastDate: string | null = null): FormState {
  const past = pastDate && /^\d{4}-\d{2}-\d{2}$/.test(pastDate) && pastDate < now().setZone(tz).toISODate()!;
  return {
    intensity: 6, zones: [], side: null, radiates: [], character: [], triggers: [], symptoms: [],
    impact: null, auraTypes: [], auraDuration: null, auraTiming: null,
    bucket: past ? '1to4h' : 'ongoing', start: past ? `${pastDate}T12:00` : nowLocalInput(tz), end: null,
    stillHurts: true, meds: [], note: '',
  };
}

/** Форма сохранённого приступа. */
export function formOfAttack(a: Attack, tz: string): FormState {
  return {
    intensity: a.intensity, zones: a.zones, side: a.side_pattern, radiates: a.radiates, character: a.character,
    triggers: a.trigger_ids, symptoms: a.symptoms, impact: a.impact ?? null, auraTypes: a.aura_types ?? [],
    auraDuration: a.aura_duration ?? null, auraTiming: a.aura_timing ?? null,
    bucket: isOngoing(a) ? 'ongoing' : a.duration_bucket,
    start: toLocalInput(a.started_at, tz), end: a.ended_at && !a.end_unknown ? toLocalInput(a.ended_at, tz) : null,
    stillHurts: isOngoing(a),
    meds: a.intakes.map((i) => ({
      key: String(i.id), med: i.medication_id, qty: i.qty, at: toLocalInput(i.taken_at, tz), intakeId: i.id,
    })),
    note: a.note,
  };
}

/** Форма записи, которую сервер не принял: из тела запроса в очереди. */
export function formOfInput(b: AttackInput, tz: string): FormState {
  const base = emptyForm(tz);
  return {
    intensity: b.intensity, zones: b.zones ?? [], side: b.side_pattern ?? null, radiates: b.radiates ?? [],
    character: b.character ?? [], triggers: b.trigger_ids ?? [], symptoms: b.symptoms ?? [], impact: b.impact ?? null,
    auraTypes: b.aura_types ?? [], auraDuration: b.aura_duration ?? null, auraTiming: b.aura_timing ?? null,
    bucket: b.duration_bucket ?? 'ongoing', start: b.started_at ? toLocalInput(b.started_at, tz) : base.start,
    end: b.ended_at ? toLocalInput(b.ended_at, tz) : null, stillHurts: !b.ended_at,
    meds: (b.intakes ?? []).map((i) => ({
      key: i.client_id ?? newClientId(), med: i.medication_id, qty: i.qty ?? 1,
      at: i.taken_at ? toLocalInput(i.taken_at, tz) : base.start,
    })),
    note: b.note ?? '',
  };
}

/**
 * Форма из черновика. Полей, которых не было в старой версии, берём из пустой формы; лекарства
 * раньше хранились словарём «id → количество и время», теперь — список приёмов.
 */
export function formOfDraft(raw: Partial<FormState>, tz: string): FormState {
  const f = { ...emptyForm(tz), ...raw };
  return { ...f, meds: draftMeds(raw.meds, f.start) };
}

export function draftMeds(meds: unknown, start: string): MedLine[] {
  if (Array.isArray(meds)) return meds as MedLine[];
  return Object.entries((meds ?? {}) as Record<string, { qty: number; time: string }>).map(([id, l]) => ({
    key: newClientId(), med: Number(id), qty: l.qty, at: atTime(start, l.time, start),
  }));
}

/** Время «на часах» в день day; больше чем за 12 часов до начала приступа — уже следующий день. */
function atTime(day: string, time: string, start: string): string {
  const at = DateTime.fromISO(`${day.slice(0, 10)}T${time}`, { zone: 'utc' });
  const from = DateTime.fromISO(start, { zone: 'utc' }).minus({ hours: 12 });
  return (at < from ? at.plus({ days: 1 }) : at).toFormat(LOCAL);
}

/** Поменяли только часы и минуты: день тот же, но не из будущего. */
export function withTime(at: string, time: string, nowLocal: string): string {
  const next = `${at.slice(0, 10)}T${time}`;
  if (next <= nowLocal) return next;
  return DateTime.fromISO(next, { zone: 'utc' }).minus({ days: 1 }).toFormat(LOCAL);
}

/** Почему конец приступа указать нельзя; null — всё в порядке. */
export function endError(s: FormState, nowLocal: string): 'before' | 'future' | null {
  if (!hasEnd(s) || !s.end) return null;
  if (s.end < s.start) return 'before';
  return s.end > nowLocal ? 'future' : null;
}

const hasEnd = (s: FormState) => s.bucket !== 'ongoing' || !s.stillHurts;

const utc = (local: string, tz: string) => fromLocalInput(local, tz) ?? now().toISO()!;

/** Поля времени приступа в запросе. При правке — только то, что пользователь поменял. */
export function timeFields(s: FormState, tz: string, saved?: { form: FormState; attack: Attack }) {
  const out: Pick<AttackInput, 'started_at' | 'ended_at' | 'duration_bucket'> = {};
  const was = saved?.form;
  if (was?.start !== s.start) out.started_at = utc(s.start, tz);

  if (was && was.bucket === s.bucket && was.end === s.end && was.stillHurts === s.stillHurts) return out;

  const end = hasEnd(s) ? (s.end ?? (s.bucket === 'ongoing' ? nowLocalInput(tz) : null)) : null;
  // Чип «Идёт сейчас» у законченного приступа не нужен: длительность сервер посчитает сам.
  if (s.bucket && !(s.bucket === 'ongoing' && end)) out.duration_bucket = s.bucket;
  if (end) {
    const at = utc(end, tz);
    // Форма знает время до минуты: конец в минуту начала не должен оказаться раньше него.
    const started = out.started_at ?? saved?.attack.started_at ?? at;
    out.ended_at = DateTime.fromISO(at) < DateTime.fromISO(started) ? started : at;
  } else if (was) out.ended_at = null;
  return out;
}

export const intakeInput = (l: MedLine, tz: string): IntakeInput => ({
  medication_id: l.med, qty: l.qty, taken_at: utc(l.at, tz), ...(l.intakeId ? {} : { client_id: l.key }),
});

/** Что сделать с приёмами при правке: добавить новые, поправить изменённые, убрать удалённые. */
export function intakeChanges(was: MedLine[], next: MedLine[], tz: string) {
  const old = new Map(was.map((l) => [l.key, l]));
  return {
    add: next.filter((l) => !l.intakeId).map((l) => intakeInput(l, tz)),
    update: next.flatMap((l) => {
      const o = old.get(l.key);
      if (!l.intakeId || !o || (o.qty === l.qty && o.at === l.at)) return [];
      return [{
        id: l.intakeId,
        ...(o.qty === l.qty ? {} : { qty: l.qty }),
        ...(o.at === l.at ? {} : { taken_at: utc(l.at, tz) }),
      }];
    }),
    remove: was.filter((l) => l.intakeId && !next.some((n) => n.key === l.key)).map((l) => l.intakeId!),
  };
}

export const bodyOf = (s: FormState) => {
  const aura = s.symptoms.includes('aura');
  return {
    intensity: s.intensity, zones: s.zones, side_pattern: s.side, radiates: s.radiates, character: s.character,
    symptoms: s.symptoms as Symptom[], trigger_ids: s.triggers, note: s.note, impact: s.impact,
    // Подробности ауры без отметки «Аура» не храним: сервер их тоже очищает.
    aura_types: aura ? s.auraTypes : [], aura_duration: aura ? s.auraDuration : null,
    aura_timing: aura ? s.auraTiming : null,
  };
};

/** Локальное время на hours часов раньше. */
export const shiftLocal = (local: string, hours: number) =>
  DateTime.fromISO(local, { zone: 'utc' }).minus({ hours }).toFormat(LOCAL);
