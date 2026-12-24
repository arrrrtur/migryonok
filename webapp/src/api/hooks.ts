import { QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useMemo } from 'react';
import { applyToAttacks, applyToCalendar, applyToToday, resolveId } from '../lib/pending';
import { useOutbox, waitingOps } from '../lib/outbox';
import { nowIn } from '../lib/time';
import { ApiError, api } from './client';
import type { Period, Today } from './types';

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      // Ошибки 4xx (например, 401 с устаревшей initData) повтором не лечатся.
      retry: (count, err) => !(err instanceof ApiError && err.status < 500) && count < 1,
      refetchOnWindowFocus: false,
      // Без сети запрос сразу завершается ошибкой, а не ждёт её: на экране сохранённые данные.
      networkMode: 'always',
      refetchOnReconnect: true,
      gcTime: 24 * 3600_000,
    },
    mutations: { networkMode: 'always' },
  },
});

export const keys = {
  me: ['me'] as const,
  medications: ['medications'] as const,
  triggers: ['triggers'] as const,
  today: ['today'] as const,
  attack: (id: number) => ['attack', id] as const,
  calendar: (month: string) => ['calendar', month] as const,
  insights: ['insights'] as const,
  report: (period: Period) => ['report', period] as const,
  reminders: ['reminders'] as const,
  midas: ['midas'] as const,
  visit: ['visit'] as const,
  doctorLink: ['doctor-link'] as const,
};

export const useMe = () => useQuery({ queryKey: keys.me, queryFn: api.me });
export const useMedications = () => useQuery({ queryKey: keys.medications, queryFn: api.medications });
export const useTriggers = () => useQuery({ queryKey: keys.triggers, queryFn: api.triggers });

/** Действия, которые ждут отправки, и всё, что нужно, чтобы показать их результат. */
function usePending() {
  const { ops, ids } = useOutbox();
  const me = useMe().data;
  const meds = useMedications().data;
  return useMemo(() => {
    const tz = me?.tz ?? 'UTC';
    return { ops, ctx: { tz, meds: meds ?? [], ids }, today: nowIn(tz).toISODate()! };
  }, [ops, ids, me, meds]);
}

/** Главная вместе с действиями, которые ещё не ушли на сервер. */
export function useToday() {
  const q = useQuery({ queryKey: keys.today, queryFn: api.today });
  const p = usePending();
  const data = useMemo(() => q.data && applyToToday(q.data, p.ops, p.ctx, p.today), [q.data, p]);
  return { ...q, data };
}

/** Держит данные главной свежими на любом экране: по ним проверяется, что очередь дошла. */
export const useKeepToday = (enabled: boolean) =>
  void useQuery({ queryKey: keys.today, queryFn: api.today, enabled, notifyOnChangeProps: [] });

/** Приступ; id бывает временным, пока запись не ушла на сервер. */
export function useAttack(localId: number | null) {
  const qc = useQueryClient();
  const p = usePending();
  const id = localId == null ? null : resolveId(p.ctx.ids, localId);
  const known = () => {
    const d = qc.getQueryData<Today>(keys.today);
    return [d?.active_attack, d?.unfinished_attack, d?.last_attack].find((a) => a?.id === id) ?? undefined;
  };
  const q = useQuery({
    queryKey: keys.attack(id ?? 0), queryFn: () => api.attack(id!), enabled: id != null && id > 0,
    // Без сети хватит того, что пришло вместе с главной.
    initialData: known, initialDataUpdatedAt: () => qc.getQueryState(keys.today)?.dataUpdatedAt,
  });
  const data = useMemo(
    () => (id == null ? undefined : applyToAttacks(q.data ? [q.data] : [], p.ops, p.ctx).get(id)),
    [q.data, p, id],
  );
  return { ...q, data };
}

export function useCalendar(month: string) {
  const q = useQuery({ queryKey: keys.calendar(month), queryFn: () => api.calendar(month) });
  const p = usePending();
  const data = useMemo(() => q.data && applyToCalendar(q.data, p.ops, p.ctx, p.today), [q.data, p]);
  return { ...q, data };
}
export const useInsights = () => useQuery({ queryKey: keys.insights, queryFn: api.insights });
export const useReport = (period: Period) =>
  useQuery({ queryKey: keys.report(period), queryFn: () => api.report(period) });
export const useReminders = () => useQuery({ queryKey: keys.reminders, queryFn: api.reminders });
export const useMidas = () => useQuery({ queryKey: keys.midas, queryFn: api.midas });
export const useVisit = () => useQuery({ queryKey: keys.visit, queryFn: api.visit });
export const useDoctorLink = () => useQuery({ queryKey: keys.doctorLink, queryFn: api.doctorLink });

/** После записи в дневник устаревают сводки на всех экранах. */
export function invalidateDiary(qc = queryClient) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: keys.today }),
    qc.invalidateQueries({ queryKey: ['calendar'] }),
    qc.invalidateQueries({ queryKey: keys.insights }),
    qc.invalidateQueries({ queryKey: ['report'] }),
    qc.invalidateQueries({ queryKey: ['attack'] }),
    qc.invalidateQueries({ queryKey: keys.medications }),
    qc.invalidateQueries({ queryKey: keys.triggers }),
  ]);
}

/**
 * Обновляет данные после действия на экране. Если оно ждёт в очереди, обновлять нечего: экран не
 * должен стоять, пока запросы без сети завершатся ошибкой. Данные обновит отправка очереди.
 */
export const refreshDiary = async (qc = queryClient) => {
  if (!waitingOps().length) await invalidateDiary(qc);
};

/** useMutation, после которой обновляются данные дневника. */
export function useDiaryMutation<A, R>(fn: (a: A) => Promise<R>) {
  const qc = useQueryClient();
  return useMutation({ mutationFn: fn, onSuccess: () => refreshDiary(qc) });
}
