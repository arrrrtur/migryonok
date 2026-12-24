// Моки подготовки к приёму: MIDAS, дата приёма, вопросы и ссылка для врача.
import { DateTime } from 'luxon';
import { ApiError } from '../api/client';
import type { Attack, DoctorLinkState, DoctorReport, MidasResult, MidasState, Period, VisitQuestion, VisitState } from '../api/types';
import { now } from '../lib/time';

export type MockHandler = (m: RegExpMatchArray, body: unknown, query: URLSearchParams) => unknown;

interface Ctx {
  attacks: () => Attack[];
  tz: () => string;
}

let nextId = 5000;

function initial() {
  return {
    midas: [{
      id: nextId++,
      answers: [4, 6, 3, 6, 2],
      score: 21,
      taken_at: '2026-08-28T17:00:00Z',
      local_date: '2026-08-28',
    }] as MidasResult[],
    visit: { visit_at: '2026-12-15T08:00:00Z', tz: 'Europe/Moscow' } as VisitState['visit'],
    questions: [
      { id: nextId++, text: 'Можно ли суматриптан чаще 2 раз в неделю?', done: false },
      { id: nextId++, text: 'Сколько ещё продолжать эренумаб?', done: false },
    ] as VisitQuestion[],
    link: null as DoctorLinkState['link'],
  };
}

let state = initial();

/** Сброс при «Удалить все мои данные». */
export function resetVisit() {
  state = { midas: [], visit: null, questions: [], link: null };
}

/** Блок «К приёму» отчёта: последний MIDAS, приём и неотмеченные вопросы. */
export function prepState(): DoctorReport['prep'] {
  const last = state.midas[0];
  return {
    midas: last ? { score: last.score, date: last.local_date } : null,
    visit_at: state.visit?.visit_at ?? null,
    questions: state.questions.filter((q) => !q.done).map((q) => q.text),
  };
}

function visitState(): VisitState {
  let reminder: string | null = null;
  if (state.visit) {
    const v = DateTime.fromISO(state.visit.visit_at).setZone(state.visit.tz);
    const at = v.minus({ days: 3 });
    if (at > now()) reminder = at.toUTC().toISO()!;
  }
  return { visit: state.visit, reminder_at: reminder, questions: state.questions };
}

function midasState(ctx: Ctx): MidasState {
  const today = now().setZone(ctx.tz());
  const from = today.minus({ months: 3 }).plus({ days: 1 }).toISODate()!;
  const to = today.toISODate()!;
  const inWindow = ctx.attacks().filter((a) => a.local_date >= from && a.local_date <= to);
  const days = new Set(inWindow.map((a) => a.local_date));
  const impact = new Set(
    inWindow.filter((a) => a.impact === 'reduced' || a.impact === 'bedridden').map((a) => a.local_date),
  );
  const last = state.midas[0];
  const due = !last || today.diff(DateTime.fromISO(last.local_date, { zone: ctx.tz() }), 'days').days >= 90;
  return { results: state.midas, due, hint: { pain_days: days.size, impact_days: impact.size, from, to } };
}

export function visitRoutes(ctx: Ctx): [string, RegExp, MockHandler][] {
  return [
    ['GET', /^\/midas$/, () => midasState(ctx)],
    ['POST', /^\/midas$/, (_, b) => {
      const answers = (b as { answers: number[] }).answers;
      if (answers.length !== 5 || answers.some((a) => a < 0 || a > 92)) throw new ApiError(422, 'bad answers');
      const r: MidasResult = {
        id: nextId++,
        answers,
        score: answers.reduce((s, a) => s + a, 0),
        taken_at: now().toISO()!,
        local_date: now().setZone(ctx.tz()).toISODate()!,
      };
      state.midas.unshift(r);
      return r;
    }],
    ['GET', /^\/visit$/, () => visitState()],
    ['PUT', /^\/visit$/, (_, b) => {
      const at = (b as { visit_at: string }).visit_at;
      if (DateTime.fromISO(at) <= now()) throw new ApiError(422, 'visit_at must be in the future');
      state.visit = { visit_at: at, tz: ctx.tz() };
      return visitState();
    }],
    ['DELETE', /^\/visit$/, () => {
      state.visit = null;
      return visitState();
    }],
    ['POST', /^\/visit\/questions$/, (_, b) => {
      const q: VisitQuestion = { id: nextId++, text: (b as { text: string }).text.trim(), done: false };
      state.questions.push(q);
      return q;
    }],
    ['DELETE', /^\/visit\/questions$/, () => {
      state.questions = state.questions.filter((q) => !q.done);
    }],
    ['PATCH', /^\/visit\/questions\/(\d+)$/, (m, b) => {
      const q = state.questions.find((x) => x.id === +m[1]);
      if (!q) throw new ApiError(404, 'not found');
      q.done = (b as { done: boolean }).done;
      return q;
    }],
    ['GET', /^\/doctor-link$/, () => ({ link: state.link })],
    ['POST', /^\/doctor-link$/, (_, b) => {
      state.link = { url: `/d/mock${nextId++}`, period: (b as { period: Period }).period, expires_at: now().plus({ days: 7 }).toISO()! };
      return { link: state.link };
    }],
    ['DELETE', /^\/doctor-link$/, () => {
      state.link = null;
    }],
  ];
}
