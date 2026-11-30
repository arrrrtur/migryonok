import { useSyncExternalStore } from 'react';
import { t } from '../i18n/ru';
import { backState, mainState, subscribe } from './buttons';
import { isRealTelegram } from './init';

/** Заменители нативных кнопок для браузера. В Telegram ничего не рисуют. */
export function FakeMainButton() {
  const state = useSyncExternalStore(subscribe, () => mainState);
  if (isRealTelegram || !state.visible) return null;
  return (
    <div className="fake-main">
      <button
        type="button"
        className="btn"
        disabled={!state.enabled || state.loading}
        onClick={() => state.onClick?.()}
      >
        {state.loading ? '…' : state.text}
      </button>
    </div>
  );
}

export function FakeBackButton() {
  const state = useSyncExternalStore(subscribe, () => backState);
  if (isRealTelegram || !state.visible) return null;
  return (
    <button type="button" className="fake-back" onClick={() => state.onClick?.()}>
      {t.common.back}
    </button>
  );
}
