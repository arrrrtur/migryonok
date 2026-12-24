import { useCallback, useEffect, useRef, useState } from 'react';
import { clearDraft, saveDraft } from './draft';
import type { FormState } from './recordForm';

/** Задержка записи черновика после изменения формы. */
const DRAFT_DELAY_MS = 400;

/**
 * Черновик новой записи: пишется, когда форма отличается от начальной, с задержкой и сразу при
 * сворачивании приложения. finish() — запись сохранена или ушла в очередь, черновик не нужен.
 */
export function useDraftAutosave(clientId: string, s: FormState) {
  const [initial] = useState(() => JSON.stringify(s));
  const done = useRef(false);
  const latest = useRef(s);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  // clientId у экземпляра формы не меняется: flush стабилен.
  const flush = useCallback(() => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
    if (done.current) return;
    if (JSON.stringify(latest.current) !== initial) saveDraft(clientId, latest.current);
  }, [clientId, initial]);

  useEffect(() => {
    latest.current = s;
    if (done.current || JSON.stringify(s) === initial) return;
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(flush, DRAFT_DELAY_MS);
  }, [s, initial, flush]);

  useEffect(() => {
    const onHide = () => {
      if (document.visibilityState === 'hidden') flush();
    };
    document.addEventListener('visibilitychange', onHide);
    window.addEventListener('pagehide', onHide);
    return () => {
      document.removeEventListener('visibilitychange', onHide);
      window.removeEventListener('pagehide', onHide);
      flush(); // ушли с экрана без сохранения — черновик остаётся
    };
  }, [flush]);

  return () => {
    done.current = true;
    if (timer.current) clearTimeout(timer.current);
    clearDraft();
  };
}
