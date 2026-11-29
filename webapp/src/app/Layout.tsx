import { NavLink, Outlet } from 'react-router';
import { t } from '../i18n/ru';

const icons = {
  today: <path d="M4 11l8-7 8 7v9h-5v-6H9v6H4z" />,
  calendar: (
    <>
      <rect x="4" y="5" width="16" height="15" rx="3" />
      <path d="M4 10h16M9 3v4M15 3v4" />
    </>
  ),
  dynamics: <path d="M4 20V10M10 20V4M16 20v-7M22 20H2" />,
  settings: (
    <>
      <circle cx="12" cy="12" r="3" />
      <path d="M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M5 19l2-2M17 7l2-2" />
    </>
  ),
};

const tabs = [
  { to: '/', key: 'today' },
  { to: '/calendar', key: 'calendar' },
  { to: '/dynamics', key: 'dynamics' },
  { to: '/settings', key: 'settings' },
] as const;

/** Корневые вкладки с нижней навигацией. */
export function TabsLayout() {
  return (
    <>
      <Outlet />
      <nav className="tabs" aria-label={t.appName}>
        {tabs.map((tab) => (
          <NavLink key={tab.key} to={tab.to} end={tab.to === '/'}>
            <svg viewBox="0 0 24 24" aria-hidden="true">
              {icons[tab.key]}
            </svg>
            {t.tabs[tab.key]}
          </NavLink>
        ))}
      </nav>
    </>
  );
}
