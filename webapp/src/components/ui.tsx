// Небольшой набор своих компонентов вместо UI-кита: всё на токенах и переменных темы Telegram.
import type { ReactNode } from 'react';
import { t } from '../i18n/ru';
import { sessionExpired } from '../api/client';
import { useMe } from '../api/hooks';
import { hhmm, inTz, nowIn } from '../lib/time';
import { closeApp, haptic } from '../telegram/init';
import { Mascot } from './Mascot';

export function Card({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <div className={`card ${className}`}>{children}</div>;
}

export function Label({ children }: { children: ReactNode }) {
  return <p className="lab">{children}</p>;
}

interface ChipOption<V extends string> {
  value: V;
  label: string;
}

/** Одиночный выбор чипами. Повторное касание снимает выбор, если allowEmpty. */
export function SingleChips<V extends string>({
  options, value, onChange, allowEmpty = true, ariaLabel,
}: {
  options: readonly ChipOption<V>[];
  value: V | null;
  onChange: (v: V | null) => void;
  allowEmpty?: boolean;
  ariaLabel?: string;
}) {
  return (
    <div className="chips" role="radiogroup" aria-label={ariaLabel}>
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={value === o.value}
          className={`chip ${value === o.value ? 'on' : ''}`}
          onClick={() => {
            haptic.selection();
            onChange(value === o.value && allowEmpty ? null : o.value);
          }}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

/** Множественный выбор чипами. */
export function MultiChips<V extends string | number>({
  options, value, onChange, extra, ariaLabel, small,
}: {
  options: readonly { value: V; label: string }[];
  value: readonly V[];
  onChange: (v: V[]) => void;
  extra?: ReactNode;
  ariaLabel?: string;
  small?: boolean;
}) {
  return (
    <div className="chips" role="group" aria-label={ariaLabel}>
      {options.map((o) => {
        const on = value.includes(o.value);
        return (
          <button
            key={String(o.value)}
            type="button"
            aria-pressed={on}
            className={`chip ${on ? 'on' : ''} ${small ? 'small' : ''}`}
            onClick={() => {
              haptic.selection();
              onChange(on ? value.filter((x) => x !== o.value) : [...value, o.value]);
            }}
          >
            {o.label}
          </button>
        );
      })}
      {extra}
    </div>
  );
}

export function Toggle({ on, onChange, label }: { on: boolean; onChange: (v: boolean) => void; label: string }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={on}
      aria-label={label}
      className={`tog ${on ? '' : 'off'}`}
      onClick={() => {
        haptic.selection();
        onChange(!on);
      }}
    />
  );
}

export function Skeleton({ height = 80, count = 1 }: { height?: number; count?: number }) {
  return (
    <>
      {Array.from({ length: count }, (_, i) => (
        <div key={i} className="skeleton" style={{ height }} aria-hidden="true" />
      ))}
    </>
  );
}

/** Скелетон экрана: несколько карточек разной высоты. */
export function ScreenSkeleton() {
  return (
    <div aria-busy="true" aria-live="polite">
      <Skeleton height={110} />
      <Skeleton height={64} />
      <Skeleton height={90} count={2} />
    </div>
  );
}

export function ErrorState({ onRetry, text = t.common.loadError }: { onRetry: () => void; text?: string }) {
  if (sessionExpired) {
    return (
      <Card className="state">
        <Mascot state="calm" />
        <p className="h">{t.common.sessionExpired}</p>
        <p className="hint">{t.common.sessionExpiredHint}</p>
        <button type="button" className="btn ghost" onClick={closeApp}>
          {t.common.close}
        </button>
      </Card>
    );
  }
  return (
    <Card className="state">
      <Mascot state="calm" />
      <p className="h">{text}</p>
      <p className="hint">{t.common.networkHint}</p>
      <button type="button" className="btn ghost" onClick={onRetry}>
        {t.common.retry}
      </button>
    </Card>
  );
}

/** «Нет связи. Данные на 14:20»: сервер не ответил, на экране сохранённое. */
function StaleNote({ at, onRetry }: { at: number; onRetry: () => void }) {
  const tz = useMe().data?.tz ?? 'utc';
  if (sessionExpired) {
    return (
      <div className="stale" role="status">
        <span>{t.offline.expired}</span>
        <button type="button" className="linkbtn" onClick={closeApp}>{t.common.close}</button>
      </div>
    );
  }
  const d = inTz(new Date(at).toISOString(), tz);
  const when = d.hasSame(nowIn(tz), 'day') ? hhmm(d) : `${d.day} ${t.monthsShort[d.month - 1]}., ${hhmm(d)}`;
  return (
    <div className="stale" role="status">
      <span>{at > 0 ? t.offline.stale(when) : t.offline.title}</span>
      <button type="button" className="linkbtn" onClick={onRetry}>{t.offline.refresh}</button>
    </div>
  );
}

export function EmptyState({ text, title, children }: { text: string; title?: string; children?: ReactNode }) {
  return (
    <Card className="state">
      <Mascot state="calm" />
      {title && <p className="h">{title}</p>}
      <p className="hint">{text}</p>
      {children}
    </Card>
  );
}

/**
 * Обёртка для запроса: скелетон, ошибка с «Повторить» или содержимое. Уже загруженные данные
 * остаются на экране, даже если фоновое обновление не удалось.
 */
export function Query<T>({
  q, stale = true, children,
}: {
  q: { data: T | undefined; isPending: boolean; isError: boolean; dataUpdatedAt?: number; refetch: () => unknown };
  /** Показывать, что данные сохранённые: на главной вместо строки бывает карточка очереди. */
  stale?: boolean;
  children: (data: T) => ReactNode;
}) {
  if (q.data !== undefined) {
    return (
      <>
        {stale && q.isError && <StaleNote at={q.dataUpdatedAt ?? 0} onRetry={() => void q.refetch()} />}
        {children(q.data)}
      </>
    );
  }
  if (q.isError) return <ErrorState onRetry={() => void q.refetch()} />;
  return <ScreenSkeleton />;
}
