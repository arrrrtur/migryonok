import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from 'react-router';
import { queryClient } from './api/hooks';
import { createRouter } from './app/router';
import { setFixedNow } from './lib/time';
import { MOCK_NOW } from './mock/data';
import { initTelegram, isMock } from './telegram/init';
import './design/app.css';

initTelegram();
if (isMock) setFixedNow(MOCK_NOW);
const router = createRouter();

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
);
