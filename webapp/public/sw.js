// Файлы приложения на устройстве. Страница всегда берётся с сервера и только без ответа — из
// сохранённого, поэтому обновления приходят сразу. Файлы в /assets/ неизменны: в имени хэш.
// Запросы к API и страницу врача не трогает.
const CACHE = 'mg-shell';
const PAGE = '/';
const PAGE_TIMEOUT_MS = 4000;
/** Файлов одной версии около 20, держим две-три последние. */
const MAX_ASSETS = 60;

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (e) => e.waitUntil(self.clients.claim()));

async function page(request) {
  const cache = await caches.open(CACHE);
  const abort = new AbortController();
  const timer = setTimeout(() => abort.abort(), PAGE_TIMEOUT_MS);
  try {
    const res = await fetch(request.url, { signal: abort.signal, cache: 'no-cache' });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    await cache.put(PAGE, res.clone());
    return res;
  } catch (e) {
    const saved = await cache.match(PAGE);
    if (saved) return saved;
    throw e;
  } finally {
    clearTimeout(timer);
  }
}

async function asset(request) {
  const cache = await caches.open(CACHE);
  const saved = await cache.match(request);
  if (saved) return saved;
  const res = await fetch(request);
  if (res.ok) {
    await cache.put(request, res.clone());
    const old = (await cache.keys()).filter((r) => new URL(r.url).pathname.startsWith('/assets/'));
    await Promise.all(old.slice(0, Math.max(0, old.length - MAX_ASSETS)).map((r) => cache.delete(r)));
  }
  return res;
}

self.addEventListener('fetch', (e) => {
  const url = new URL(e.request.url);
  if (e.request.method !== 'GET' || url.origin !== self.location.origin) return;
  if (url.pathname.startsWith('/assets/')) e.respondWith(asset(e.request));
  else if (e.request.mode === 'navigate' && url.pathname === PAGE) e.respondWith(page(e.request));
});
