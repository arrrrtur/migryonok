// Инициализация Telegram Mini Apps SDK (tma.js, бывший @telegram-apps/sdk).
// Документация: https://docs.telegram-mini-apps.com/packages/tma-js-sdk
import {
  backButton,
  copyTextToClipboard,
  hapticFeedback,
  init,
  initData,
  isTMA,
  mainButton,
  miniApp,
  mockTelegramEnv,
  popup,
  requestWriteAccess,
  retrieveRawInitData,
  retrieveRawLaunchParams,
  shareURL,
  swipeBehavior,
  themeParams,
  viewport,
} from '@tma.js/sdk-react';
import { telegramThemes } from '../design/tokens';

const params = new URLSearchParams(window.location.search);

/**
 * initData текущего запуска прямо из адреса, до того как cleanLaunchHash его почистит.
 * SDK при неудачном разборе параметров молча берёт их из sessionStorage, а там на iPhone может
 * лежать initData прошлого запуска: сервер отвечает 401 даже после перезапуска. Строку из
 * адреса не разбираем схемой — её проверяет сервер.
 */
const launchInitData = (() => {
  const raw = window.location.hash.slice(1) + '&' + window.location.search.slice(1);
  return new URLSearchParams(raw.replace(/[?#]/g, '&')).get('tgWebAppData');
})();

/** `?mock=1` — работа на моковых данных макета без backend. */
export const isMock = params.get('mock') === '1';

/** Приложение запущено внутри настоящего клиента Telegram. */
export let isRealTelegram = false;

/** Тема для открытия вне Telegram: `?theme=dark` (скриншоты), иначе светлая. */
const fallbackTheme = params.get('theme') === 'dark' ? 'dark' : 'light';

/**
 * Вне Telegram подставляем фейковое окружение со светлой (или `?theme=dark`) темой, чтобы UI
 * можно было открыть в браузере. Backend такую initData не примет: подпись фейковая — для
 * работы без backend есть `?mock=1`.
 */
function mockOutsideTelegram() {
  const user = JSON.stringify({ id: 1, first_name: 'Артур', language_code: 'ru' });
  mockTelegramEnv({
    launchParams: {
      tgWebAppPlatform: 'tdesktop',
      tgWebAppVersion: '9.6',
      tgWebAppThemeParams: telegramThemes[fallbackTheme],
      tgWebAppData: new URLSearchParams([
        ['user', user],
        ['auth_date', String(Math.floor(Date.now() / 1000))],
        ['hash', 'dev'],
        ['signature', 'dev'],
      ]),
    },
  });
}

export function initTelegram() {
  isRealTelegram = isTMA();
  if (!isRealTelegram) mockOutsideTelegram();

  init();
  initData.restore();

  if (miniApp.mount.isAvailable()) {
    miniApp.mount();
    miniApp.bindCssVars();
  }
  if (themeParams.mount.isAvailable()) {
    themeParams.mount();
    themeParams.bindCssVars(); // --tg-theme-bg-color, --tg-theme-button-color …
  }
  if (viewport.mount.isAvailable()) {
    viewport
      .mount()
      .then(() => {
        // --tg-viewport-stable-height и безопасные отступы (Bot API 8.0+).
        if (viewport.bindCssVars.isAvailable()) viewport.bindCssVars();
        if (viewport.expand.isAvailable()) viewport.expand();
      })
      .catch(() => {});
  }
  if (swipeBehavior.mount.isAvailable()) swipeBehavior.mount();
  if (backButton.mount.isAvailable()) backButton.mount();
  if (mainButton.mount.isAvailable()) mainButton.mount();
  if (miniApp.ready.isAvailable()) miniApp.ready();

  document.documentElement.dataset.tgTheme = themeParams.isDark() ? 'dark' : 'light';
  cleanLaunchHash();
}

/**
 * Telegram передаёт параметры запуска в хеше: `#tgWebAppData=…&tgWebAppVersion=…`. Hash-роутер
 * принял бы это за путь и показал 404, поэтому после чтения параметров (SDK сохраняет их в
 * sessionStorage) убираем их из адреса, оставляя маршрут, если он был (`#/quiet?…&tgWebApp…`).
 */
export function cleanLaunchHash() {
  const hash = window.location.hash.slice(1);
  const at = hash.search(/[#?&]?tgWebApp/);
  if (at < 0) return;
  try {
    retrieveRawLaunchParams(); // сохранить параметры до очистки адреса
  } catch {
    /* вне Telegram параметров может не быть */
  }
  const route = hash.slice(0, at);
  const path = route.startsWith('/') ? route : '/';
  window.history.replaceState(window.history.state, '', window.location.pathname + window.location.search + '#' + path);
}

/** Сырая строка initData: уходит на сервер в заголовке Authorization. */
export function rawInitData(): string {
  return launchInitData ?? retrieveRawInitData() ?? '';
}

/** Id пользователя этого запуска: чьи данные на устройстве. Сервер берёт id только из проверенной подписи. */
export function launchUserId(): string {
  try {
    return String((JSON.parse(new URLSearchParams(rawInitData()).get('user') ?? '{}') as { id?: number }).id ?? '');
  } catch {
    return '';
  }
}

/** Закрывает Mini App: следующий запуск из бота придёт со свежей initData. */
export function closeApp() {
  if (miniApp.close.isAvailable()) miniApp.close();
  else window.location.reload();
}

/** IANA-таймзона устройства, например Europe/Moscow. В initData её нет. */
export function deviceTimezone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
}

/** Стартовый параметр: из бота можно открыть сразу нужный экран (`?screen=quiet`). */
export function startScreen(): string | null {
  return params.get('screen') ?? initData.startParam() ?? null;
}

export const haptic = {
  selection() {
    if (hapticFeedback.selectionChanged.isAvailable()) hapticFeedback.selectionChanged();
  },
  success() {
    if (hapticFeedback.notificationOccurred.isAvailable()) hapticFeedback.notificationOccurred('success');
  },
  error() {
    if (hapticFeedback.notificationOccurred.isAvailable()) hapticFeedback.notificationOccurred('error');
  },
};

/** Отключает закрытие приложения вертикальным свайпом (ползунок, 3D-голова). */
export function setVerticalSwipe(enabled: boolean) {
  if (enabled) {
    if (swipeBehavior.enableVertical.isAvailable()) swipeBehavior.enableVertical();
  } else if (swipeBehavior.disableVertical.isAvailable()) {
    swipeBehavior.disableVertical();
  }
}

/** Подтверждение нативным попапом Telegram; вне Telegram — window.confirm. */
export async function confirmDialog(message: string, okText: string): Promise<boolean> {
  if (isRealTelegram && popup.show.isAvailable()) {
    const id = await popup.show({
      message,
      buttons: [{ id: 'ok', type: 'destructive', text: okText }, { type: 'cancel' }],
    });
    return id === 'ok';
  }
  return window.confirm(message);
}

/**
 * Просит разрешение боту писать первым (нужно для напоминаний), если его ещё нет.
 * Вне Telegram считаем, что разрешение есть.
 */
export async function askWriteAccess(): Promise<boolean> {
  if (!isRealTelegram) return true;
  if (!requestWriteAccess.isAvailable()) return false;
  try {
    const status = (await (requestWriteAccess() as unknown as Promise<string>)) ?? '';
    return status === 'allowed';
  } catch {
    return false;
  }
}

/**
 * Цвет шапки, фона и нижней панели Telegram. Тихий режим красит их в тёмный, чтобы вокруг
 * Mini App не было светлой рамки. null — вернуть цвета темы.
 */
export function setChromeColor(color: `#${string}` | null) {
  const c = color ?? 'bg_color';
  if (miniApp.setHeaderColor.isAvailable()) miniApp.setHeaderColor(color ?? 'bg_color');
  if (miniApp.setBgColor.isAvailable()) miniApp.setBgColor(c as `#${string}`);
  if (miniApp.setBottomBarColor.isAvailable()) miniApp.setBottomBarColor(color ?? 'bottom_bar_bg_color');
}

/**
 * Делится ссылкой: системное меню «Поделиться» (WhatsApp, почта…), если оно есть, иначе выбор
 * чата Telegram. false — поделиться нечем, ссылку стоит скопировать.
 */
export async function shareLink(url: string, text: string): Promise<boolean> {
  if (typeof navigator.share === 'function') {
    try {
      await navigator.share({ url, text });
      return true;
    } catch (e) {
      // Пользователь закрыл меню — это не ошибка.
      return e instanceof DOMException && e.name === 'AbortError';
    }
  }
  if (isRealTelegram && shareURL.isAvailable()) {
    shareURL(url, text);
    return true;
  }
  return false;
}

/** Копирует текст в буфер обмена (в Telegram — через SDK). */
export async function copyText(text: string): Promise<boolean> {
  try {
    await copyTextToClipboard(text);
    return true;
  } catch {
    return false;
  }
}
