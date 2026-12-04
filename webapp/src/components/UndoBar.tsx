import { t } from '../i18n/ru';
import { undo, usePendingUndo } from '../lib/undo';
import { haptic } from '../telegram/init';

/** Панель «Приступ удалён · Отменить» внизу экрана, пока отложенное действие ждёт. */
export function UndoBar() {
  const a = usePendingUndo();
  if (!a) return null;
  return (
    <div className="toast undo" role="status">
      {a.text}
      {' · '}
      <button type="button" className="undo-btn" onClick={() => {
        haptic.selection();
        undo();
      }}>
        {t.undo.action}
      </button>
    </div>
  );
}
