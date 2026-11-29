// Инициализация Telegram Mini Apps SDK.
// Документация SDK: https://docs.telegram-mini-apps.com/packages/telegram-apps-sdk/3-x
import {
  init,
  initData,
  isTMA,
  miniApp,
  mockTelegramEnv,
  retrieveRawInitData,
  themeParams,
  viewport,
} from '@telegram-apps/sdk-react';

/**
 * Вне Telegram (обычный браузер на localhost) подставляем фейковое окружение,
 * чтобы UI можно было открыть и вёрстать без телефона. Backend такую initData
 * не примет: подпись фейковая.
 */
function mockOutsideTelegram() {
  if (isTMA()) return;
  const user = JSON.stringify({ id: 1, first_name: 'Dev', language_code: 'ru' });
  mockTelegramEnv({
    launchParams: {
      tgWebAppPlatform: 'tdesktop',
      tgWebAppVersion: '8.0',
      tgWebAppThemeParams: {
        bg_color: '#ffffff',
        text_color: '#000000',
        hint_color: '#8e8e93',
        link_color: '#2481cc',
        button_color: '#2481cc',
        button_text_color: '#ffffff',
        secondary_bg_color: '#efeff4',
      },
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
  if (import.meta.env.DEV) mockOutsideTelegram();

  init();
  initData.restore();

  if (miniApp.mountSync.isAvailable()) {
    miniApp.mountSync();
    miniApp.bindCssVars(); // --tg-bg-color, --tg-header-color …
  }
  if (themeParams.mountSync.isAvailable()) {
    themeParams.mountSync();
    themeParams.bindCssVars(); // --tg-theme-bg-color, --tg-theme-button-color …
  }
  if (viewport.mount.isAvailable()) {
    viewport.mount().then(() => viewport.bindCssVars()).catch(() => {});
  }
  if (miniApp.ready.isAvailable()) miniApp.ready();
}

/** Сырая строка initData: уходит на сервер в заголовке Authorization. */
export function rawInitData(): string {
  return retrieveRawInitData() ?? '';
}

/** IANA-таймзона устройства, например Europe/Moscow. В initData её нет. */
export function deviceTimezone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone;
}
