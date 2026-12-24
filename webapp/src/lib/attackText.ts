import type { Attack, Trigger } from '../api/types';
import { t } from '../i18n/ru';
import { formatDuration, inTz } from './time';
import { zonesShort } from './zones';

const lower = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);

/** «Виски, пульсирующая · 5 ч 20 мин» */
export function attackTitle(a: Attack): string {
  const where = zonesShort(a.zones);
  const what = a.character.length ? t.record.characters[a.character[0]] : '';
  const head = [where, where ? lower(what) : what].filter(Boolean).join(', ');
  const dur = a.end_unknown
    ? t.today.endUnknown
    : a.ended_at
    ? formatDuration(inTz(a.ended_at, 'utc').diff(inTz(a.started_at, 'utc')).toMillis())
    : t.today.activeFor('').trim();
  return [head || t.pain.labels[a.intensity], dur].filter(Boolean).join(' · ');
}

const reliefText = { full: t.today.helped, partial: t.today.helpedPartly, none: t.today.notHelped } as const;

/** «Недосып, экран · Суматриптан 50 мг помог» */
export function attackDetails(a: Attack, triggers: Trigger[], opts: { prefix?: boolean } = {}): string {
  const names = a.trigger_ids
    .map((id) => triggers.find((x) => x.id === id)?.title)
    .filter(Boolean)
    .map((n, i) => (i ? lower(n!) : n!));
  const meds = a.intakes.map((i) =>
    [i.medication_name, i.dose, i.relief ? reliefText[i.relief] : ''].filter(Boolean).join(' '),
  );
  const tr = names.length ? (opts.prefix ? `${t.calendar.triggers}: ` : '') + names.join(', ') : '';
  const md = meds.length ? meds.join(', ') : opts.prefix ? t.calendar.noMeds : '';
  return [tr, md].filter(Boolean).join(' · ');
}
