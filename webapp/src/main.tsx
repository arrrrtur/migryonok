import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from 'react-router';
import { queryClient } from './api/hooks';
import { createRouter } from './app/router';
import { startErrorLog } from './lib/errorLog';
import { restoreCache, startCache } from './lib/offlineCache';
import { loadOutbox } from './lib/outbox';
import { startServiceWorker } from './lib/serviceWorker';
import { setStorageOwner } from './lib/store';
import { setFixedNow } from './lib/time';
import { APP_VERSION } from './lib/version';
import { MOCK_NOW } from './mock/data';
import { initTelegram, isMock, launchUserId } from './telegram/init';
import './design/app.css';

initTelegram();
setStorageOwner(launchUserId());
loadOutbox();
startErrorLog();
if (isMock) setFixedNow(MOCK_NOW);
else {
  restoreCache(queryClient, APP_VERSION);
  startCache(queryClient, APP_VERSION);
}
startServiceWorker();
const router = createRouter();

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
);
