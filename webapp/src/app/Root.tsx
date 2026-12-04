import { useEffect } from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router';
import { useMe } from '../api/hooks';
import { ErrorState, ScreenSkeleton } from '../components/ui';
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
      <FakeMainButton />
    </div>
  );
}
