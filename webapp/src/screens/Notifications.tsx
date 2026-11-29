import { useNavigate } from 'react-router';
import { EmptyState } from '../components/ui';
import { t } from '../i18n/ru';
import { useBackButton } from '../telegram/buttons';

// Заглушка: экран уведомлений появится в изменении notifications.
export function Notifications() {
  const nav = useNavigate();
  useBackButton(() => nav(-1));
  return (
    <main className="screen">
      <EmptyState text={t.notifications.title} />
    </main>
  );
}
