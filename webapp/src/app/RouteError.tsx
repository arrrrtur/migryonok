import { Navigate, isRouteErrorResponse, useRouteError } from 'react-router';
import { ErrorState } from '../components/ui';
import { t } from '../i18n/ru';
import { logError } from '../lib/errorLog';
import { clearCache } from '../lib/offlineCache';

/** Ошибка маршрута: неизвестный путь ведёт на главную, остальное — экран с «Повторить». */
export function RouteError() {
  const err = useRouteError();
  if (isRouteErrorResponse(err) && err.status === 404) return <Navigate to="/" replace />;
  console.error(err);
  // Сбой мог случиться из-за сохранённых данных: после перезагрузки экран возьмёт их с сервера.
  clearCache();
  logError(err);
  return (
    <div className="app">
      <main className="screen">
        <ErrorState text={t.common.loadError} onRetry={() => window.location.reload()} />
      </main>
    </div>
  );
}
