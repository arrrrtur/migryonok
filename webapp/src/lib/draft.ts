// Черновик новой записи приступа. Пишется по мере заполнения формы, чтобы запись не пропала,
// если Telegram закрыл Mini App, сел телефон или пользователь вышел без сохранения.
// Хранится в localStorage (синхронно — переживает внезапное закрытие) и в Telegram CloudStorage
// (переживает очистку вебвью, доступен на другом устройстве). При чтении берём более свежий.
import { DateTime } from 'luxon';
import type { Medication } from '../api/types';
import { t } from '../i18n/ru';
import type { FormState } from '../screens/Record';
import { cloudDelete, cloudGet, cloudSet } from '../telegram/cloud';
import { createStore, readLocal, useStore, writeLocal } from './store';
import { hhmm, now } from './time';

export interface Draft {
  /** Когда черновик сохранён, ISO UTC. */
  saved_at: string;
  /** UUID будущей записи: тот же уйдёт в POST /attacks. */
  client_id: string;
  form: FormState;
}

/** Черновик старше — не предлагаем (как идущий приступ на главной). */
export const DRAFT_TTL_HOURS = 72;

const LOCAL_KEY = 'mg.draft';
const CLOUD_KEY = 'draft_record';

/** undefined — ещё не прочитан, null — черновика нет. */
const store = createStore<Draft | null | undefined>(undefined);

export const useDraft = () => useStore(store);
export const currentDraft = () => store.get() ?? null;

/** Проверяет форму и срок; битый или старый черновик — null. */
export function parseDraft(raw: unknown, at = now()): Draft | null {
  const d = (typeof raw === 'string' ? safeJson(raw) : raw) as Partial<Draft> | null;
  if (!d || typeof d !== 'object' || typeof d.saved_at !== 'string' || typeof d.client_id !== 'string') return null;
  const f = d.form;
  if (!f || typeof f.intensity !== 'number' || typeof f.start !== 'string') return null;
  const saved = DateTime.fromISO(d.saved_at);
  if (!saved.isValid || at.diff(saved).as('hours') > DRAFT_TTL_HOURS) return null;
  return d as Draft;
}

function safeJson(s: string): unknown {
  try {
    return JSON.parse(s);
  } catch {
    return null;
  }
}

/** Читает черновик из обоих хранилищ при запуске. Старый — удаляет. */
export async function loadDraft(): Promise<Draft | null> {
  const local = readLocal<unknown>(LOCAL_KEY);
  // Локальный черновик показываем сразу, облако (до 1,5 с) может только заменить его более свежим.
  if (store.get() === undefined) store.set(parseDraft(local));
  const cloud = await cloudGet(CLOUD_KEY);
  if (store.get()?.saved_at !== parseDraft(local)?.saved_at) return store.get() ?? null; // форма уже переписала
  const candidates = [parseDraft(local), parseDraft(cloud)].filter((d): d is Draft => d != null);
  candidates.sort((a, b) => b.saved_at.localeCompare(a.saved_at));
  const d = candidates[0] ?? null;
  if (!d && (local != null || cloud != null)) clearDraft();
  else store.set(d);
  return d;
}

export function saveDraft(client_id: string, form: FormState) {
  const d: Draft = { saved_at: now().toUTC().toISO()!, client_id, form };
  writeLocal(LOCAL_KEY, d);
  const json = JSON.stringify(d);
  // Не помещается в облако (длинная заметка) — убираем там старую версию, чтобы она не победила.
  if (!cloudSet(CLOUD_KEY, json)) cloudDelete(CLOUD_KEY);
  store.set(d);
}

export function clearDraft() {
  writeLocal(LOCAL_KEY, null);
  cloudDelete(CLOUD_KEY);
  store.set(null);
}

/** «Сегодня 14:20, сила 6, суматриптан» — для карточки на главной. */
export function draftSummary(d: Draft, tz: string, meds: Medication[]): string {
  const start = DateTime.fromISO(d.form.start, { zone: tz });
  const today = now().setZone(tz).startOf('day');
  const day = start.hasSame(today, 'day')
    ? t.draft.today
    : start.hasSame(today.minus({ days: 1 }), 'day')
      ? t.draft.yesterday
      : `${start.day} ${t.monthsShort[start.month - 1]}.`;
  const names = Object.keys(d.form.meds ?? {})
    .map((id) => meds.find((m) => m.id === Number(id))?.name)
    .filter((n): n is string => !!n)
    .map((n) => n.charAt(0).toLowerCase() + n.slice(1));
  return [`${day} ${hhmm(start)}`, t.draft.intensity(d.form.intensity), ...names].join(', ');
}

/** UUID записи; в старых вебвью без crypto.randomUUID — из getRandomValues. */
export function newClientId(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID();
  const b = crypto.getRandomValues(new Uint8Array(16));
  b[6] = (b[6] & 0x0f) | 0x40;
  b[8] = (b[8] & 0x3f) | 0x80;
  const h = [...b].map((x) => x.toString(16).padStart(2, '0')).join('');
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}
