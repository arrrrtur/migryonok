import { t } from '../i18n/ru';
import { Sheet } from './Sheet';

/** Полный текст о хранении данных. Смысл текста изменился — увеличиваем POLICY_VERSION. */
export function PolicySheet({ onClose }: { onClose: () => void }) {
  return (
    <Sheet title={t.policy.title} onClose={onClose}>
      <div className="policy">
        {t.policy.sections.map((s) => (
          <section key={s.title}>
            <h3>{s.title}</h3>
            {s.text.map((p) => <p key={p}>{p}</p>)}
          </section>
        ))}
      </div>
      <button type="button" className="btn" onClick={onClose}>{t.policy.close}</button>
    </Sheet>
  );
}

/** Коротко: что хранится, где, сколько и кто видит. */
export function PolicyPoints() {
  return (
    <dl className="points">
      {t.policy.points.map((p) => (
        <div key={p.title}>
          <dt>{p.title}</dt>
          <dd>{p.text}</dd>
        </div>
      ))}
    </dl>
  );
}
