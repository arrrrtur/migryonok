import { useEffect, useState } from 'react';
import { initDataUser, useSignal } from '@telegram-apps/sdk-react';
import { getMe, setTimezone, type Me } from './api';

// Каркас главного экрана по макету: приветствие, большая кнопка «Болит сейчас»,
// сводка месяца. Экраны и навигация появятся по спекам из openspec/specs.
export default function App() {
  const tgUser = useSignal(initDataUser);
  const [me, setMe] = useState<Me | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    getMe().then(setMe).catch((e: Error) => setError(e.message));
  }, []);

  return (
    <main className="screen">
      <header>
        <p className="hint">Привет, {tgUser?.first_name ?? 'друг'}</p>
        <h1>Как голова сегодня?</h1>
      </header>

      <button className="pain-button" type="button">
        Болит сейчас
      </button>

      <section className="card">
        <div className="stat">
          <span className="stat-value">—</span>
          <span className="hint">дней с болью в этом месяце</span>
        </div>
        <div className="stat">
          <span className="stat-value">—</span>
          <span className="hint">дней с таблетками</span>
        </div>
      </section>

      {me?.tz_mismatch && me.device_tz && (
        <section className="card">
          <p>
            Похоже, вы в другом часовом поясе ({me.device_tz}). Присылать напоминания по
            местному времени?
          </p>
          <button
            className="secondary"
            type="button"
            onClick={() =>
              setTimezone(me.device_tz!).then(() => setMe({ ...me, tz: me.device_tz!, tz_mismatch: false }))
            }
          >
            Да, по местному
          </button>
        </section>
      )}

      {error && <p className="hint">Сервер недоступен: {error}</p>}
    </main>
  );
}
