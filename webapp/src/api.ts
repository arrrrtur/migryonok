import { deviceTimezone, rawInitData } from './telegram';

const BASE = import.meta.env.VITE_API_URL ?? '';

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

/** Запрос к backend: подпись initData + таймзона устройства в каждом запросе. */
export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const res = await fetch(BASE + path, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      Authorization: `tma ${rawInitData()}`,
      'X-Timezone': deviceTimezone(),
      ...init.headers,
    },
  });
  if (!res.ok) throw new ApiError(res.status, (await res.text()) || `HTTP ${res.status}`);
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

export interface Me {
  id: number;
  first_name: string;
  tz: string;
  onboarded: boolean;
  device_tz?: string;
  tz_mismatch: boolean;
}

export const getMe = () => api<Me>('/api/v1/me');
export const setTimezone = (tz: string) =>
  api<void>('/api/v1/me/timezone', { method: 'PUT', body: JSON.stringify({ tz }) });
