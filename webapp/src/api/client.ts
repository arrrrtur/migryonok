import { deviceTimezone, isMock, rawInitData } from '../telegram/init';
import type {
  Attack, AttackInput, AttackPatch, CalendarMonth, DoctorLinkState, DoctorReport, ErrorReport, Insights, Intake, IntakeInput, Me,
  Medication, MedicationInput, MedReminderInput, MidasResult, MidasState, OnboardingInput, Period,
  ReadingInput, Relief, ReminderPatch, ReminderSettings, Today, Trigger, VisitQuestion, VisitState,
} from './types';

/** Версия текста согласия и политики (t.policy); текущую версию сервер держит в consentVersion. */
export const POLICY_VERSION = 1;

const BASE = (import.meta.env.VITE_API_URL ?? '') + '/api/v1';

/**
 * Telegram ответил 401: подпись initData устарела (сервер принимает её 24 часа) или не прошла
 * проверку. Повтор запроса не поможет — нужна свежая initData, то есть перезапуск Mini App.
 * Так бывает, когда приложение долго висело свёрнутым на телефоне.
 */
export let sessionExpired = false;

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

type Method = 'GET' | 'POST' | 'PATCH' | 'PUT' | 'DELETE';

/** Сколько ждать ответа. Дольше — считаем, что сети нет: действие уйдёт из очереди. */
const TIMEOUT_MS = 8_000;
/** Отчёт сервер собирает и отправляет в чат, это дольше обычного запроса. */
const REPORT_TIMEOUT_MS = 60_000;

/** Запрос к backend: подпись initData + таймзона устройства в каждом запросе. */
export async function request<T>(method: Method, path: string, body?: unknown, timeout = TIMEOUT_MS): Promise<T> {
  if (isMock) {
    const { mockRequest } = await import('../mock/server');
    return mockRequest<T>(method, path, body);
  }
  const abort = new AbortController();
  const timer = setTimeout(() => abort.abort(), timeout);
  try {
    return await send<T>(method, path, body, abort.signal);
  } catch (e) {
    // Прерванный по времени запрос — то же, что его отсутствие: fetch без сети бросает TypeError.
    if (abort.signal.aborted) throw new TypeError(`no response in ${timeout} ms`);
    throw e;
  } finally {
    clearTimeout(timer);
  }
}

async function send<T>(method: Method, path: string, body: unknown, signal: AbortSignal): Promise<T> {
  const res = await fetch(BASE + path, {
    method,
    signal,
    headers: {
      'Content-Type': 'application/json',
      Authorization: `tma ${rawInitData()}`,
      'X-Timezone': deviceTimezone(),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!res.ok) {
    if (res.status === 401) sessionExpired = true;
    let msg = `HTTP ${res.status}`;
    try {
      msg = ((await res.json()) as { error?: string }).error ?? msg;
    } catch {
      /* тело не JSON */
    }
    throw new ApiError(res.status, msg);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

const q = (params: Record<string, string>) => '?' + new URLSearchParams(params).toString();

export const api = {
  me: () => request<Me>('GET', '/me'),
  setTimezone: (tz: string) => request<void>('PUT', '/me/timezone', { tz }),
  patchMe: (p: { write_access?: boolean; track_cycle?: boolean }) => request<Me>('PATCH', '/me', p),
  deleteMe: () => request<void>('DELETE', '/me'),
  consent: (version: number) => request<Me>('PUT', '/me/consent', { version }),
  /** Все данные дневника в чат с ботом: таблицы и полный файл. */
  exportAll: () => request<void>('POST', '/export', {}, REPORT_TIMEOUT_MS),
  onboarding: (p: OnboardingInput) => request<Me>('POST', '/onboarding', p),

  medications: () => request<Medication[]>('GET', '/medications'),
  createMedication: (p: MedicationInput) => request<Medication>('POST', '/medications', p),
  updateMedication: (id: number, p: Partial<MedicationInput>) =>
    request<Medication>('PATCH', `/medications/${id}`, p),
  setMedicationReminder: (id: number, p: MedReminderInput) =>
    request<Medication>('PUT', `/medications/${id}/reminder`, p),

  triggers: () => request<Trigger[]>('GET', '/triggers'),
  createTrigger: (title: string) => request<Trigger>('POST', '/triggers', { title }),

  today: () => request<Today>('GET', '/today'),
  attack: (id: number) => request<Attack>('GET', `/attacks/${id}`),
  attacks: (from: string, to: string) => request<Attack[]>('GET', '/attacks' + q({ from, to })),
  createAttack: (p: AttackInput) => request<Attack>('POST', '/attacks', p),
  updateAttack: (id: number, p: AttackPatch) => request<Attack>('PATCH', `/attacks/${id}`, p),
  deleteAttack: (id: number) => request<void>('DELETE', `/attacks/${id}`),
  addIntake: (attackId: number, p: IntakeInput) =>
    request<Intake>('POST', `/attacks/${attackId}/intakes`, p),
  /** Сила боли в идущем приступе; ответ — приступ со всеми замерами. */
  addReading: (attackId: number, p: ReadingInput) => request<Attack>('POST', `/attacks/${attackId}/readings`, p),
  /** Лекарство без приступа. */
  addLooseIntake: (p: IntakeInput) => request<Intake>('POST', '/intakes', p),
  updateIntake: (id: number, p: { qty?: number; relief?: Relief | null; taken_at?: string }) =>
    request<Intake>('PATCH', `/intakes/${id}`, p),
  deleteIntake: (id: number) => request<void>('DELETE', `/intakes/${id}`),
  restReminder: (attackId: number) =>
    request<{ fire_at: string }>('POST', `/attacks/${attackId}/rest`),

  calendar: (month: string) => request<CalendarMonth>('GET', '/calendar' + q({ month })),
  insights: () => request<Insights>('GET', '/insights'),
  report: (period: Period) => request<DoctorReport>('GET', '/report' + q({ period })),
  reportPdf: (period: Period) => request<void>('POST', '/reports/pdf', { period }, REPORT_TIMEOUT_MS),
  /** Таблицы приступов, приёмов и дней в чат с ботом. */
  reportCsv: (period: Period) => request<void>('POST', '/reports/csv', { period }, REPORT_TIMEOUT_MS),
  /** Ставит или снимает отметку «месячные начались» на локальную дату. */
  setCycleStart: (date: string, on: boolean) => request<void>(on ? 'PUT' : 'DELETE', `/cycle/starts/${date}`),
  setPainFree: (date: string, on: boolean) => request<void>(on ? 'PUT' : 'DELETE', `/days/${date}/pain-free`),

  midas: () => request<MidasState>('GET', '/midas'),
  saveMidas: (answers: number[]) => request<MidasResult>('POST', '/midas', { answers }),

  visit: () => request<VisitState>('GET', '/visit'),
  setVisit: (visitAt: string) => request<VisitState>('PUT', '/visit', { visit_at: visitAt }),
  clearVisit: () => request<VisitState>('DELETE', '/visit'),
  addQuestion: (text: string) => request<VisitQuestion>('POST', '/visit/questions', { text }),
  setQuestionDone: (id: number, done: boolean) =>
    request<VisitQuestion>('PATCH', `/visit/questions/${id}`, { done }),
  clearDoneQuestions: () => request<void>('DELETE', '/visit/questions'),

  doctorLink: () => request<DoctorLinkState>('GET', '/doctor-link'),
  createDoctorLink: (period: Period) => request<DoctorLinkState>('POST', '/doctor-link', { period }),
  revokeDoctorLink: () => request<void>('DELETE', '/doctor-link'),

  /** Ошибка приложения для журнала сервера: без данных дневника (lib/errorLog). */
  logError: (p: ErrorReport) => request<void>('POST', '/client-errors', p),

  reminders: () => request<ReminderSettings>('GET', '/reminders'),
  updateReminders: (p: ReminderPatch) => request<ReminderSettings>('PATCH', '/reminders', p),
};
