import { useNavigate } from 'react-router';
import { EmptyState } from '../components/ui';
import { t } from '../i18n/ru';
import { useBackButton } from '../telegram/buttons';

// Заглушка: тихий режим появится в изменении quiet-mode.
export function Quiet() {
  const nav = useNavigate();
  useBackButton(() => nav('/'));
  return (
    <main className="screen">
      <EmptyState text={t.quiet.title} />
    </main>
  );
}
