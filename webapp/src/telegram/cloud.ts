// Telegram CloudStorage (Bot API 6.9+): до 1024 ключей на пользователя, значение до 4096 символов.
// Хранится на серверах Telegram и доступно с любого устройства пользователя. Вне Telegram и в
// старых клиентах недоступно — вызывающий код дублирует данные в localStorage.
// https://core.telegram.org/bots/webapps#cloudstorage
import { cloudStorage } from '@tma.js/sdk-react';
import { isRealTelegram } from './init';

/** Максимальная длина значения в CloudStorage. */
export const CLOUD_VALUE_MAX = 4096;

/** Сколько ждём ответа Telegram при чтении: дольше — работаем без облака. */
const READ_TIMEOUT_MS = 1500;

const available = (f: { isAvailable(): boolean }) => isRealTelegram && f.isAvailable();

/** Значение ключа или null, если ключа нет, облако недоступно или не ответило вовремя. */
export async function cloudGet(key: string): Promise<string | null> {
  if (!available(cloudStorage.getItem)) return null;
  try {
    const v = await Promise.race([
      cloudStorage.getItem(key) as Promise<string>,
      new Promise<null>((resolve) => setTimeout(() => resolve(null), READ_TIMEOUT_MS)),
    ]);
    return v || null;
  } catch {
    return null;
  }
}

/** Записывает значение без ожидания ответа; слишком длинное не пишет. */
export function cloudSet(key: string, value: string): boolean {
  if (value.length > CLOUD_VALUE_MAX || !available(cloudStorage.setItem)) return false;
  (cloudStorage.setItem(key, value) as Promise<void>).catch(() => {});
  return true;
}

export function cloudDelete(key: string) {
  if (!available(cloudStorage.deleteItem)) return;
  (cloudStorage.deleteItem(key) as Promise<void>).catch(() => {});
}
