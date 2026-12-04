import { useEffect } from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router';
import { api } from '../api/client';
import { invalidateDiary, useMe } from '../api/hooks';
import { ErrorState, ScreenSkeleton } from '../components/ui';
import { UndoBar } from '../components/UndoBar';
import { deleteAttackNow } from '../lib/deleteAttack';
import { loadDraft } from '../lib/draft';
import { startOutbox } from '../lib/outbox';
import { startUndo } from '../lib/undo';
import { FakeBackButton, FakeMainButton } from '../telegram/FakeButtons';
import { startScreen } from '../telegram/init';

let startHandled = false;

/**
 * Корень приложения: профиль (GET /me создаёт пользователя), перенаправление на онбординг
 * и стартовый экран из бота (`?screen=quiet` / start_param).
 */
export function Root() {
  const me = useMe();
  const nav = useNavigate();
  const loc = useLocation();
  const ready = !!me.data?.onboarded;

  // Записи не теряются: черновик, очередь без сети и отложенное удаление (UX 3).
  useEffect(() => {
    void loadDraft();
  }, []);
  useEffect(() => {
    if (!ready) return;
    const stopOutbox = startOutbox(api.createAttack, () => void invalidateDiary());
    const stopUndo = startUndo(deleteAttackNow);
    return () => {
      stopOutbox();
      stopUndo();
    };
  }, [ready]);

  useEffect(() => {
    if (!me.data) return;
    if (!me.data.onboarded) {
      if (loc.pathname !== '/onboarding') nav('/onboarding', { replace: true });
      return;
    }
    if (!startHandled) {
      startHandled = true;
      const s = startScreen();
      if (s === 'quiet') nav('/quiet');
      else if (s === 'record') nav('/record');
      else if (s === 'notifications') nav('/notifications');
      else if (s === 'visit') nav('/visit');
      else if (s === 'calendar') nav('/calendar');
      else if (s === 'kit') nav('/kit'); // «Добавить в аптечку» после «Болит» в чате
      else if (s && /^kit-\d+$/.test(s)) nav(`/kit/${s.slice(4)}`); // «Другая дата» укола из бота
      else if (s && /^record-\d+$/.test(s)) nav(`/record/${s.slice(7)}`); // «Подробнее в дневнике» из бота
    }
  }, [me.data, loc.pathname, nav]);

  return (
    <div className="app">
      <FakeBackButton />
      {me.isError ? (
        <div className="screen">
          <ErrorState onRetry={() => void me.refetch()} />
        </div>
      ) : me.isPending ? (
        <div className="screen">
          <ScreenSkeleton />
        </div>
      ) : (
        <Outlet />
      )}
      <UndoBar />
      <FakeMainButton />
    </div>
  );
}
