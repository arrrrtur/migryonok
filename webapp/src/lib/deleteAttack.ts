import { ApiError, api } from '../api/client';
import { invalidateDiary } from '../api/hooks';
import { t } from '../i18n/ru';
import { scheduleUndo } from './undo';

/** DELETE приступа; 404 — уже удалён (например, с другого устройства), это не ошибка. */
export async function deleteAttackNow(id: number) {
  try {
    await api.deleteAttack(id);
  } catch (e) {
    if (!(e instanceof ApiError && e.status === 404)) throw e;
  }
  await invalidateDiary();
}

/** Удаление приступа с «Отменить» на 5 секунд: приступ сразу скрыт, на сервере — потом. */
export function deleteAttackWithUndo(id: number) {
  scheduleUndo({ key: `attack:${id}`, text: t.undo.attackDeleted, attackId: id, commit: () => deleteAttackNow(id) });
}
