import { QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError, api } from './client';
import type { Period } from './types';

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      // Ошибки 4xx (например, 401 с устаревшей initData) повтором не лечатся.
      retry: (count, err) => !(err instanceof ApiError && err.status < 500) && count < 1,
      refetchOnWindowFocus: false,
    },
  },
});

export const keys = {
  me: ['me'] as const,
  medications: ['medications'] as const,
  triggers: ['triggers'] as const,
  today: ['today'] as const,
  attack: (id: number) => ['attack', id] as const,
  calendar: (month: string) => ['calendar', month] as const,
  stats: (p: Period) => ['stats', p] as const,
  reminders: ['reminders'] as const,
  midas: ['midas'] as const,
  visit: ['visit'] as const,
  doctorLink: ['doctor-link'] as const,
};

export const useMe = () => useQuery({ queryKey: keys.me, queryFn: api.me });
export const useMedications = () => useQuery({ queryKey: keys.medications, queryFn: api.medications });
export const useTriggers = () => useQuery({ queryKey: keys.triggers, queryFn: api.triggers });
export const useToday = () => useQuery({ queryKey: keys.today, queryFn: api.today });
export const useAttack = (id: number | null) =>
  useQuery({ queryKey: keys.attack(id ?? 0), queryFn: () => api.attack(id!), enabled: id != null });
export const useCalendar = (month: string) =>
  useQuery({ queryKey: keys.calendar(month), queryFn: () => api.calendar(month) });
export const useStats = (p: Period) => useQuery({ queryKey: keys.stats(p), queryFn: () => api.stats(p) });
export const useReminders = () => useQuery({ queryKey: keys.reminders, queryFn: api.reminders });
export const useMidas = () => useQuery({ queryKey: keys.midas, queryFn: api.midas });
export const useVisit = () => useQuery({ queryKey: keys.visit, queryFn: api.visit });
export const useDoctorLink = () => useQuery({ queryKey: keys.doctorLink, queryFn: api.doctorLink });

/** После записи в дневник устаревают сводки на всех экранах. */
export function invalidateDiary(qc = queryClient) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: keys.today }),
    qc.invalidateQueries({ queryKey: ['calendar'] }),
    qc.invalidateQueries({ queryKey: ['stats'] }),
    qc.invalidateQueries({ queryKey: ['attack'] }),
    qc.invalidateQueries({ queryKey: keys.medications }),
    qc.invalidateQueries({ queryKey: keys.triggers }),
  ]);
}

/** useMutation, после которой обновляются данные дневника. */
export function useDiaryMutation<A, R>(fn: (a: A) => Promise<R>) {
  const qc = useQueryClient();
  return useMutation({ mutationFn: fn, onSuccess: () => invalidateDiary(qc) });
}
