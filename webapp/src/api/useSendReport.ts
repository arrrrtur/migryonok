import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { t } from '../i18n/ru';
import { askWriteAccess, haptic } from '../telegram/init';
import { api, ApiError } from './client';
import { keys } from './hooks';
import type { Period } from './types';

type Kind = 'pdf' | 'csv' | 'all';

/**
 * Отправка отчёта, таблиц или всех данных в чат с ботом: если бот не может писать (409), просит разрешение и
 * повторяет.
 */
export function useSendReport(showToast: (msg: string) => void) {
  const qc = useQueryClient();
  const [sending, setSending] = useState<Kind | null>(null);

  const run = async (kind: Kind, post: () => Promise<void>) => {
    setSending(kind);
    try {
      try {
        await post();
      } catch (e) {
        if (!(e instanceof ApiError) || e.status !== 409) throw e;
        // Бот не может писать: просим разрешение и пробуем ещё раз.
        if (!(await askWriteAccess())) {
          showToast(t.doctor.needsWrite);
          return;
        }
        await api.patchMe({ write_access: true });
        await qc.invalidateQueries({ queryKey: keys.me });
        await post();
      }
      haptic.success();
      showToast(t.doctor.sent[kind]);
    } catch (e) {
      showToast(e instanceof ApiError && e.status === 429 ? t.doctor.wait : t.common.saveError);
    } finally {
      setSending(null);
    }
  };

  const send = (period: Period, kind: 'pdf' | 'csv') =>
    run(kind, () => (kind === 'pdf' ? api.reportPdf(period) : api.reportCsv(period)));
  const sendAll = () => run('all', api.exportAll);

  return { send, sendAll, sending };
}
