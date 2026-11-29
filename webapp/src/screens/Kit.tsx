import { useNavigate } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import { keys, useMedications } from '../api/hooks';
import type { Medication } from '../api/types';
import { PillIcon } from '../components/PillIcon';
import { Card, EmptyState, Label, Query, Toggle } from '../components/ui';
import { t } from '../i18n/ru';
import { useBackButton, useMainButton } from '../telegram/buttons';

function doseLine(m: Medication) {
  return [m.dose, t.kit.kinds[m.kind]].filter(Boolean).join(' · ');
}

function MedRow({ m, i }: { m: Medication; i: number }) {
  const nav = useNavigate();
  const limit = m.monthly_limit_days;
  return (
    <button type="button" className="med" onClick={() => nav(`/kit/${m.id}`)}>
      <PillIcon index={i} />
      <div className="grow">
        {m.name}
        <div className="hint">{doseLine(m)}</div>
      </div>
      {limit != null && <span className="hint num">{t.kit.daysOf(m.days_this_month, limit)}</span>}
      {limit != null && (
        <div className="usage" aria-hidden="true">
          <i style={{
            width: `${Math.min(100, (m.days_this_month / limit) * 100)}%`,
            background: `var(--mg-pill-${i % 5})`,
          }} />
        </div>
      )}
    </button>
  );
}

function PreventiveRow({ m, i }: { m: Medication; i: number }) {
  const nav = useNavigate();
  const qc = useQueryClient();
  const rem = m.reminder ?? { enabled: false, local_time: '09:00' };
  return (
    <div className="med">
      <PillIcon index={i + 3} round />
      <button type="button" className="grow linkbtn" style={{ color: 'inherit', textAlign: 'left' }}
        onClick={() => nav(`/kit/${m.id}`)}>
        {m.name}
        <div className="hint">{[m.dose, rem.enabled ? t.kit.daily(rem.local_time) : null].filter(Boolean).join(' · ')}</div>
      </button>
      <Toggle on={rem.enabled} label={t.kit.remind} onChange={async (enabled) => {
        await api.setMedicationReminder(m.id, { ...rem, enabled });
        await qc.invalidateQueries({ queryKey: keys.medications });
      }} />
    </div>
  );
}

export function Kit() {
  const nav = useNavigate();
  const q = useMedications();
  useBackButton(() => nav(-1));
  useMainButton({ text: t.kit.add, onClick: () => nav('/kit/new') });

  return (
    <main className="screen with-main">
      <Query q={q}>
        {(list) => {
          const active = list.filter((m) => !m.archived);
          const pain = active.filter((m) => m.kind !== 'preventive');
          const prev = active.filter((m) => m.kind === 'preventive');
          const archived = list.filter((m) => m.archived);
          return (
            <>
              <Label>{t.kit.mine}</Label>
              {pain.length ? (
                <Card>{pain.map((m, i) => <MedRow key={m.id} m={m} i={i} />)}</Card>
              ) : (
                <EmptyState text={t.kit.empty} />
              )}
              <Label>{t.kit.preventive}</Label>
              <Card>
                {prev.length ? prev.map((m, i) => <PreventiveRow key={m.id} m={m} i={i} />) : (
                  <p className="hint" style={{ margin: 0 }}>{t.kit.preventiveEmpty}</p>
                )}
              </Card>
              <p className="hint" style={{ margin: 4 }}>{t.kit.hint}</p>
              {archived.length > 0 && (
                <>
                  <Label>{t.kit.archived}</Label>
                  <Card>{archived.map((m, i) => <MedRow key={m.id} m={m} i={i} />)}</Card>
                </>
              )}
            </>
          );
        }}
      </Query>
    </main>
  );
}
