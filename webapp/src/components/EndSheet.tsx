// «Когда прошло?»: готовые варианты и своё время. Конец из будущего или раньше начала не принимается.
import { useState } from 'react';
import type { Attack, AttackPatch } from '../api/types';
import { t } from '../i18n/ru';
import { endPresets } from '../lib/readings';
import { fromLocalInput, now, toLocalInput } from '../lib/time';
import { Sheet } from './Sheet';

export function EndSheet({ a, tz, initial, presets = true, onClose, onEnd }: {
  a: Attack;
  tz: string;
  /** Время в поле «Другое время»; по умолчанию сейчас. */
  initial?: string;
  presets?: boolean;
  onClose: () => void;
  onEnd: (end: AttackPatch) => Promise<void>;
}) {
  const nowIso = now().toISO()!;
  const [busy, setBusy] = useState(false);
  const [value, setValue] = useState(() => toLocalInput(initial ?? nowIso, tz));
  const start = toLocalInput(a.started_at, tz);
  const max = toLocalInput(nowIso, tz);
  const error = !value ? null : value < start ? t.record.endBeforeStart : value > max ? t.record.endInFuture : null;

  const finish = async (end: AttackPatch) => {
    setBusy(true);
    try {
      await onEnd(end);
    } finally {
      setBusy(false);
    }
  };
  const own = () => {
    const at = fromLocalInput(value, tz)!;
    // Поле знает время до минуты: конец в минуту начала не должен оказаться раньше него.
    void finish({ ended_at: value === start ? a.started_at : at });
  };

  return (
    <Sheet title={t.live.endTitle} onClose={onClose}>
      <div className="stack">
        {presets && (
          <>
            <button type="button" className="btn" disabled={busy} onClick={() => void finish({ end: true })}>{t.live.endNow}</button>
            {endPresets(a).map((p) => (
              <button key={p.minutes} type="button" className="btn ghost" disabled={busy}
                onClick={() => void finish({ ended_at: p.at.toISO()! })}>
                {t.live.endAgo[p.minutes]}
              </button>
            ))}
          </>
        )}
        <div className="inp">
          <label htmlFor="end-at">{presets ? t.live.endOther : t.live.endAt}</label>
          <input id="end-at" type="datetime-local" value={value} min={start} max={max} aria-invalid={!!error}
            aria-describedby={error ? 'end-error' : undefined} onChange={(e) => setValue(e.target.value)} />
        </div>
        {error && <p id="end-error" className="field-error" role="alert">{error}</p>}
        <button type="button" className={`btn ${presets ? 'ghost' : ''}`} disabled={busy || !value || !!error} onClick={own}>
          {t.live.endSave}
        </button>
      </div>
    </Sheet>
  );
}
