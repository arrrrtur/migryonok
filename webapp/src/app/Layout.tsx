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
  insights: <path d="M4 20V10M10 20V4M16 20v-7M22 20H2" />,
  kit: <path d="M7.5 16.5l9-9a4 4 0 015.7 5.7l-9 9a4 4 0 01-5.7-5.7zM12 12l5.7 5.7" transform="translate(-2.8 -2.8)" />,
  doctor: (
    <>
      <path d="M6 3h8l4 4v14H6z" />
      <path d="M12 10v7M8.5 13.5h7" />
    </>
  ),
};

const tabs = [
  { to: '/', key: 'today' },
  { to: '/calendar', key: 'calendar' },
  { to: '/kit', key: 'kit' },
  { to: '/insights', key: 'insights' },
  { to: '/doctor', key: 'doctor' },
] as const;

/** Корневые вкладки с нижней навигацией. */
export function TabsLayout() {
  return (
    <>
      <Outlet />
      <nav className="tabs" aria-label={t.appName}>
        {tabs.map((tab) => (
          <NavLink key={tab.key} to={tab.to} end>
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
