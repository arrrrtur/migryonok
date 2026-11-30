/** Значок лекарства из макета: капсула в цвете из токенов (по кругу, по id). */
export function PillIcon({ index, round = false }: { index: number; round?: boolean }) {
  const i = Math.abs(index) % 5;
  return (
    <span className="pill" style={{ background: `var(--mg-pill-bg-${i})` }} aria-hidden="true">
      <svg viewBox="0 0 20 20">
        {round ? (
          <circle cx="10" cy="10" r="7" fill={`var(--mg-pill-${i})`} />
        ) : (
          <>
            <rect x="2" y="7" width="16" height="6" rx="3" fill={`var(--mg-pill-${i})`} />
            <rect x="10" y="7" width="8" height="6" rx="3" fill="var(--mg-bg)" opacity=".7" />
          </>
        )}
      </svg>
    </span>
  );
}
