import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { t } from '../i18n/ru';
import { askWriteAccess, haptic } from '../telegram/init';
import { api, ApiError } from './client';
import { keys } from './hooks';
import type { Period } from './types';

/**
 * Отправка PDF-отчёта в чат с ботом: если бот не может писать (409), просит разрешение и
 * повторяет. Общая для «Динамики» и экрана «К врачу».
 */
export function useSendReport(showToast: (msg: string) => void) {
  const qc = useQueryClient();
  const [sending, setSending] = useState(false);

  const send = async (period: Period) => {
    setSending(true);
    try {
      try {
        await api.reportPdf(period);
      } catch (e) {
        if (!(e instanceof ApiError) || e.status !== 409) throw e;
        // Бот не может писать: просим разрешение и пробуем ещё раз.
        if (!(await askWriteAccess())) {
          showToast(t.dynamics.reportNeedsWrite);
          return;
        }
        await api.patchMe({ write_access: true });
        await qc.invalidateQueries({ queryKey: keys.me });
        await api.reportPdf(period);
      }
      haptic.success();
      showToast(t.dynamics.reportSent);
    } catch (e) {
      showToast(e instanceof ApiError && e.status === 429 ? t.dynamics.reportWait : t.common.saveError);
    } finally {
      setSending(false);
    }
  };

  return { send, sending };
}
