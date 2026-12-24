import type { DoctorReport } from '../api/types';
import { t } from '../i18n/ru';
import { painVar } from '../lib/pain';

const CELLS = 31;
/** Цвет дня с болью, сила которой не записана. */
const UNRATED = 5;

const fill = (d: DoctorReport['calendar'][number]) =>
  (d.state === 'pain' ? { background: painVar(d.intensity ?? UNRATED) } : undefined);

/** Дни отчёта по месяцам: боль, без боли, нет записи. */
export function DayStrip({ calendar, months }: Pick<DoctorReport, 'calendar' | 'months'>) {
  return (
    <div className="strip">
      {months.map((m) => {
        const days = new Map(calendar.filter((d) => d.date.startsWith(m.month)).map((d) => [Number(d.date.slice(8)), d]));
        const name = t.monthsNom[Number(m.month.slice(5)) - 1];
        const totals = t.doctor.month(m.pain_days, m.med_days);
        return (
          <div key={m.month}>
            <p><b>{name}</b> <span className="hint">{totals}</span></p>
            <div className="sr" role="img" aria-label={`${name}: ${totals}`}>
              {Array.from({ length: CELLS }, (_, i) => {
                const d = days.get(i + 1);
                return <i key={i} className={d?.state ?? ''} style={d && fill(d)} />;
              })}
            </div>
          </div>
        );
      })}
      <p className="hint strip-key">
        <span><i className="pain" />{t.doctor.legend.pain}</span>
        <span><i className="free" />{t.doctor.legend.free}</span>
        <span><i className="none" />{t.doctor.legend.none}</span>
      </p>
    </div>
  );
}
