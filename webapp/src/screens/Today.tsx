import { EmptyState } from '../components/ui';
import { t } from '../i18n/ru';

// Заглушка вкладки: экран появится в следующих изменениях OpenSpec.
export function Today() {
  return (
    <main className="screen with-tabs">
      <EmptyState text={t.appSubtitle} />
    </main>
  );
}
