import { useNavigate } from 'react-router';
import { EmptyState } from '../components/ui';
import { t } from '../i18n/ru';

// Заглушка главной: полный экран появится в изменении today-and-calendar.
export function Today() {
  const nav = useNavigate();
  return (
    <main className="screen with-tabs">
      <button type="button" className="big" onClick={() => nav('/record')}>
        <svg width="22" height="22" viewBox="0 0 24 24" fill="none" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true">
          <path d="M12 5v14M5 12h14" />
        </svg>
        {t.today.hurtsNow}
      </button>
      <EmptyState text={t.appSubtitle} />
    </main>
  );
}
