import { diary } from '../api/diary';
import { refreshDiary } from '../api/hooks';
import { t } from '../i18n/ru';
import { scheduleUndo } from './undo';

/** Удаляет приступ; без сети удаление ждёт в очереди. */
export async function deleteAttackNow(id: number) {
  await diary.deleteAttack(id);
  await refreshDiary();
}

/** Удаление приступа с «Отменить» на 5 секунд: приступ сразу скрыт, на сервере — потом. */
export function deleteAttackWithUndo(id: number) {
  scheduleUndo({ key: `attack:${id}`, text: t.undo.attackDeleted, attackId: id, commit: () => deleteAttackNow(id) });
}
