import { createHashRouter, Navigate } from 'react-router';
import { RouteError } from './RouteError';
import { DynamicsScreen } from './LazyScreens';
import { TabsLayout } from './Layout';
import { Root } from './Root';
import { Today } from '../screens/Today';
import { Calendar } from '../screens/Calendar';
import { Settings } from '../screens/Settings';
import { Onboarding } from '../screens/Onboarding';
import { Kit } from '../screens/Kit';
import { KitEdit } from '../screens/KitEdit';
import { Notifications } from '../screens/Notifications';
import { Record } from '../screens/Record';
import { Quiet } from '../screens/Quiet';
import { Visit } from '../screens/Visit';
import { Midas } from '../screens/Midas';

// Hash-роутер: у Mini App нет серверных путей, а Telegram открывает один URL.
// Создаётся после initTelegram: к этому моменту из хеша убраны параметры запуска Telegram.
export const createRouter = () => createHashRouter([
  {
    element: <Root />,
    errorElement: <RouteError />,
    children: [
      {
        element: <TabsLayout />,
        children: [
          { path: '/', element: <Today /> },
          { path: '/calendar', element: <Calendar /> },
          { path: '/dynamics', element: <DynamicsScreen /> },
          { path: '/settings', element: <Settings /> },
        ],
      },
      { path: '/onboarding', element: <Onboarding /> },
      { path: '/kit', element: <Kit /> },
      { path: '/kit/:id', element: <KitEdit /> },
      { path: '/notifications', element: <Notifications /> },
      { path: '/record', element: <Record /> },
      { path: '/record/:id', element: <Record /> },
      { path: '/quiet', element: <Quiet /> },
      { path: '/quiet/:id', element: <Quiet /> },
      { path: '/visit', element: <Visit /> },
      { path: '/midas', element: <Midas /> },
      { path: '*', element: <Navigate to="/" replace /> },
    ],
  },
]);
