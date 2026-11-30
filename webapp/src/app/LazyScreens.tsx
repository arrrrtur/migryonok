import { lazy, Suspense } from 'react';
import { ScreenSkeleton } from '../components/ui';

// Графики (recharts) грузятся отдельным чанком только на экране динамики.
const Dynamics = lazy(() => import('../screens/Dynamics'));

export function DynamicsScreen() {
  return (
    <Suspense fallback={<main className="screen"><ScreenSkeleton /></main>}>
      <Dynamics />
    </Suspense>
  );
}
