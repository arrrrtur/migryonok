import type { Medication } from './types';
import { t } from '../i18n/ru';
import { hhmm, inTz } from '../lib/time';
import { scheduleUndo } from '../lib/undo';
import { haptic } from '../telegram/init';
import { diary } from './diary';
import { refreshDiary, useMe } from './hooks';

/**
 * Приём лекарства сейчас, в приступ attack или без него. Приём записан сразу: если приложение
 * закроют, он останется, «Отменить» его удаляет. Возвращает, получилось ли.
 */
export function useTakeMed(showToast: (msg: string) => void) {
  const tz = useMe().data?.tz ?? 'utc';
  return async (m: Medication, attack: number | null): Promise<boolean> => {
    const fail = () => showToast(t.common.saveError);
    try {
      const i = await diary.addIntake(attack, m.id);
      haptic.success();
      scheduleUndo({
        key: `intake:${i.id}`, text: t.undo.tookLoose(m.name, hhmm(inTz(i.taken_at, tz))), commit: () => {},
        undo: () => void diary.deleteIntake(i.id).then(() => refreshDiary(), fail),
      });
      await refreshDiary();
      return true;
    } catch {
      fail();
      return false;
    }
  };
}
