/**
 * Service worker хранит файлы приложения: оно откроется, даже если сервер не отвечает. Работает в
 * Telegram для Android и Windows; в вебвью iPhone и Mac его нет, там ничего не меняется.
 */
export function startServiceWorker() {
  if (!import.meta.env.PROD || !('serviceWorker' in navigator)) return;
  navigator.serviceWorker.register('/sw.js').catch(() => {});
}
