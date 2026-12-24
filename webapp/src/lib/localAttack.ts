// Приступ, собранный на устройстве: пока действие ждёт отправки, экран показывает его результат.
// Правила те же, что на backend (internal/journal); ими же пользуется моковый режим.
import { DateTime } from 'luxon';
import type { Attack, AttackInput, AttackPatch, DurationBucket, Intake, IntakeInput, Medication } from '../api/types';
import { peakOf, withPeak, withReading } from './readings';
import { bucketFor, endFor, lastDate, type End } from './span';

const iso = (d: DateTime) => d.toUTC().toISO()!;

export function buildIntake(p: IntakeInput, c: { id: number; attackId: number | null; med?: Medication; at: DateTime }): Intake {
  return {
    id: c.id,
    attack_id: c.attackId,
    medication_id: p.medication_id,
    medication_name: c.med?.name ?? '',
    dose: c.med?.dose ?? '',
    qty: p.qty ?? 1,
    taken_at: p.taken_at ?? iso(c.at),
    relief: null,
  };
}

/** Поля конца приступа по чипу или явному времени (как journal.NewEnd на backend). */
function endOf(startedAt: string, bucket: DurationBucket | null, ended: string | null | undefined, at: DateTime, tz: string) {
  const started = DateTime.fromISO(startedAt);
  const e: End = ended ? { at: DateTime.fromISO(ended), unknown: false } : endFor(bucket, started, at, tz);
  return {
    ended_at: e.at ? iso(e.at) : null,
    end_unknown: e.unknown,
    last_date: lastDate(started, e, tz),
    duration_bucket: ended ? bucketFor(started, e.at!, bucket) : bucket,
  };
}

export function buildAttack(p: AttackInput, c: { id: number; tz: string; at: DateTime; intakes: Intake[] }): Attack {
  const started = p.started_at ?? iso(c.at);
  const aura = p.symptoms?.includes('aura');
  return {
    id: c.id,
    started_at: started,
    ...endOf(started, p.duration_bucket ?? 'ongoing', p.ended_at, c.at, c.tz),
    local_date: DateTime.fromISO(started).setZone(c.tz).toISODate()!,
    tz: c.tz,
    intensity: p.intensity,
    readings: [{ at: started, intensity: p.intensity }],
    seen_at: started,
    zones: p.zones ?? [],
    side_pattern: p.side_pattern ?? null,
    radiates: p.radiates ?? [],
    character: p.character ?? [],
    symptoms: p.symptoms ?? [],
    impact: p.impact ?? null,
    aura_types: aura ? p.aura_types ?? [] : [],
    aura_duration: aura ? p.aura_duration ?? null : null,
    aura_timing: aura ? p.aura_timing ?? null : null,
    trigger_ids: p.trigger_ids ?? [],
    note: p.note ?? '',
    quiet_mode_used: p.quiet_mode_used ?? false,
    intakes: c.intakes,
  };
}

/** Приступ с новым замером. */
export function measured(a: Attack, at: DateTime, intensity: number): Attack {
  const readings = withReading(a.readings, at, intensity);
  return { ...a, readings, intensity: peakOf(readings), seen_at: iso(at) };
}

/** Приступ после правки p, сделанной в момент at. */
export function patched(a: Attack, p: AttackPatch, at: DateTime): Attack {
  const { end, end_dismissed: _, client_id: __, ended_at: endedAt, duration_bucket: bucket, ...rest } = p;
  const next: Attack = { ...a, ...Object.fromEntries(Object.entries(rest).filter(([, v]) => v !== undefined)) };
  if (p.intensity != null && p.intensity !== a.intensity) next.readings = withPeak(a.readings, a.intensity, p.intensity);
  if (p.started_at) next.local_date = DateTime.fromISO(p.started_at).setZone(a.tz).toISODate()!;
  const setEnd = (b: DurationBucket | null, e?: string | null) => Object.assign(next, endOf(next.started_at, b, e, at, a.tz));
  if (end) setEnd(null, iso(at));
  else if (endedAt !== undefined || (bucket !== undefined && bucket !== a.duration_bucket)) setEnd(bucket ?? a.duration_bucket, endedAt);
  else if (p.started_at) setEnd(a.duration_bucket, a.ended_at);
  if (!next.symptoms.includes('aura')) Object.assign(next, { aura_types: [], aura_duration: null, aura_timing: null });
  return next;
}
