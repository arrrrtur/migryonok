import type { Today } from '../api/types';
import { t } from '../i18n/ru';
import { nowIn } from '../lib/time';

/** Дни с обезболивающими за месяц до порога: одна шкала на главной и в аптечке. */
export function PillGauge({ d, tz, label, onClick }: {
  d: Today['pill_days']; tz: string;
  /** Куда ведёт касание: для озвучивания. */
  label: string; onClick: () => void;
}) {
  const { count, limit, warning } = d;
  const month = t.monthsIn[nowIn(tz).month - 1];
  return (
    <button type="button" className="card gauge" onClick={onClick}>
      <span className="row">
        <span className="h grow">{t.gauge.title(count)}</span>
        <span className="chev" role="img" aria-label={label}>›</span>
      </span>
      <span className="segs" role="img" aria-label={t.gauge.aria(count, limit)}>
        {Array.from({ length: limit }, (_, i) => <i key={i} className={i < count ? 'on' : ''} />)}
      </span>
      {warning
        ? <span className="warn" role="note">{t.calendar.warn(warning.days, month, warning.limit)}</span>
        : <span className="hint">{count < limit ? t.gauge.left(month, limit, limit - count) : t.gauge.over(month, limit)}</span>}
    </button>
  );
}
