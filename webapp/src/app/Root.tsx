import { useEffect } from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router';
import { flushDiary } from '../api/diary';
import { useKeepToday, useMe } from '../api/hooks';
import { ErrorState, ScreenSkeleton } from '../components/ui';
import { UndoBar } from '../components/UndoBar';
import { deleteAttackNow } from '../lib/deleteAttack';
import { loadDraft } from '../lib/draft';
import { startOutbox } from '../lib/outbox';
import { startUndo } from '../lib/undo';
import { FakeBackButton, FakeMainButton } from '../telegram/FakeButtons';
import { startScreen } from '../telegram/init';

let startHandled = false;

/** Части приложения, которые грузятся отдельно, забираем заранее: без сети они уже на устройстве. */
function usePreload(ready: boolean) {
  useEffect(() => {
    if (!ready) return;
    const timer = setTimeout(() => {
      void import('../components/Head3D').catch(() => {});
    }, PRELOAD_DELAY_MS);
    return () => clearTimeout(timer);
  }, [ready]);
}
/** После запуска сначала грузится то, что на экране. */
const PRELOAD_DELAY_MS = 3000;

/**
 * Корень приложения: профиль (GET /me создаёт пользователя), перенаправление на онбординг
 * и стартовый экран из бота (`?screen=quiet` / start_param).
 */
export function Root() {
  const me = useMe();
  const nav = useNavigate();
  const loc = useLocation();
  const ready = !!me.data?.onboarded;

  useKeepToday(ready);
  usePreload(ready);

  // Записи не теряются: черновик, очередь без сети и отложенное удаление (UX 3).
  useEffect(() => {
    void loadDraft();
  }, []);
  useEffect(() => {
    if (!ready) return;
    const stopOutbox = startOutbox(() => void flushDiary());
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
      else if (s === 'visit') nav('/doctor');
      else if (s === 'calendar') nav('/calendar');
      else if (s === 'kit') nav('/kit'); // «Добавить в аптечку» после «Болит» в чате
      else if (s && /^kit-\d+$/.test(s)) nav(`/kit/${s.slice(4)}`); // «Другая дата» укола из бота
      else if (s && /^day-\d{4}-\d{2}-\d{2}$/.test(s)) nav(`/record?date=${s.slice(4)}`); // «Добавить подробности» о дне из бота
      else if (s && /^record-\d+$/.test(s)) nav(`/record/${s.slice(7)}`); // «Подробнее в дневнике» из бота
    }
  }, [me.data, loc.pathname, nav]);

  return (
    <div className="app">
      <FakeBackButton />
      {me.data ? (
        <Outlet />
      ) : me.isError ? (
        <div className="screen">
          <ErrorState onRetry={() => void me.refetch()} />
        </div>
      ) : (
        <div className="screen">
          <ScreenSkeleton />
        </div>
      )}
      <UndoBar />
      <FakeMainButton />
    </div>
  );
}
