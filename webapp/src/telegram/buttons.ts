// Нативные MainButton и BackButton Telegram. Вне Telegram (браузер, ?mock=1, скриншоты)
// те же кнопки рисуются на странице, чтобы экраны совпадали с макетами.
import { useEffect, useLayoutEffect, useRef, useSyncExternalStore } from 'react';
import { backButton, mainButton } from '@tma.js/sdk-react';
import { isRealTelegram } from './init';

interface MainState {
  text: string;
  visible: boolean;
  enabled: boolean;
  loading: boolean;
  onClick: (() => void) | null;
}

export let mainState: MainState = { text: '', visible: false, enabled: true, loading: false, onClick: null };
export let backState: { visible: boolean; onClick: (() => void) | null } = { visible: false, onClick: null };
const listeners = new Set<() => void>();
const emit = () => listeners.forEach((l) => l());
export const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => listeners.delete(l);
};

let offMain: VoidFunction | null = null;
let offBack: VoidFunction | null = null;

function syncNativeMain() {
  if (!isRealTelegram) return;
  offMain?.();
  offMain = null;
  if (!mainState.visible) {
    if (mainButton.hide.isAvailable()) mainButton.hide();
    return;
  }
  if (mainButton.setParams.isAvailable()) {
    mainButton.setParams({
      text: mainState.text,
      isVisible: true,
      isEnabled: mainState.enabled,
      isLoaderVisible: mainState.loading,
    });
  }
  const cb = mainState.onClick;
  if (cb && mainButton.onClick.isAvailable()) offMain = mainButton.onClick(cb);
}

function syncNativeBack() {
  if (!isRealTelegram) return;
  offBack?.();
  offBack = null;
  if (!backState.visible) {
    if (backButton.hide.isAvailable()) backButton.hide();
    return;
  }
  if (backButton.show.isAvailable()) backButton.show();
  const cb = backState.onClick;
  if (cb && backButton.onClick.isAvailable()) offBack = backButton.onClick(cb);
}

export interface MainButtonOptions {
  text: string;
  onClick: () => void;
  enabled?: boolean;
  loading?: boolean;
  visible?: boolean;
}

/** Показывает MainButton, пока экран смонтирован. */
export function useMainButton({ text, onClick, enabled = true, loading = false, visible = true }: MainButtonOptions) {
  const cbRef = useRef(onClick);
  useLayoutEffect(() => {
    cbRef.current = onClick;
  });

  useEffect(() => {
    mainState = { text, visible, enabled, loading, onClick: () => cbRef.current() };
    syncNativeMain();
    emit();
  }, [text, enabled, loading, visible]);

  useEffect(
    () => () => {
      mainState = { ...mainState, visible: false, onClick: null };
      syncNativeMain();
      emit();
    },
    [],
  );
}

/** Показывает BackButton, пока экран смонтирован. */
export function useBackButton(onClick: () => void) {
  const cbRef = useRef(onClick);
  useLayoutEffect(() => {
    cbRef.current = onClick;
  });

  useEffect(() => {
    backState = { visible: true, onClick: () => cbRef.current() };
    syncNativeBack();
    emit();
    return () => {
      backState = { visible: false, onClick: null };
      syncNativeBack();
      emit();
    };
  }, []);
}

/** Есть ли сейчас MainButton (нужно для отступа снизу у страницы). */
export function useMainButtonVisible() {
  return useSyncExternalStore(subscribe, () => mainState.visible);
}
