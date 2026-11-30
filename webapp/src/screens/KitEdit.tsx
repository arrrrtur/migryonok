import { useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import { keys, useMedications } from '../api/hooks';
import type { MedKind, Medication } from '../api/types';
import { Card, Query, SingleChips, Toggle } from '../components/ui';
import { useToast } from '../components/useToast';
import { t } from '../i18n/ru';
import { useBackButton, useMainButton } from '../telegram/buttons';
import { haptic } from '../telegram/init';

const KINDS: MedKind[] = ['triptan', 'nsaid', 'analgesic', 'other', 'preventive'];
const defaultLimit = (k: MedKind) => (k === 'preventive' ? null : k === 'triptan' ? 10 : 15);

function Form({ med }: { med: Medication | null }) {
  const nav = useNavigate();
  const qc = useQueryClient();
  const [toast, showToast] = useToast();
  const [name, setName] = useState(med?.name ?? '');
  const [dose, setDose] = useState(med?.dose ?? '');
  const [kind, setKind] = useState<MedKind>(med?.kind ?? 'nsaid');
  const [limit, setLimit] = useState<number | null>(med ? med.monthly_limit_days : 15);
  const [remOn, setRemOn] = useState(med?.reminder?.enabled ?? false);
  const [remTime, setRemTime] = useState(med?.reminder?.local_time ?? '09:00');
  const [saving, setSaving] = useState(false);

  const back = () => nav(-1);

  const save = async () => {
    if (!name.trim()) return;
    setSaving(true);
    try {
      const body = { name: name.trim(), dose: dose.trim(), kind, monthly_limit_days: limit };
      const saved = med ? await api.updateMedication(med.id, body) : await api.createMedication(body);
      if (kind === 'preventive' && (remOn || saved.reminder?.enabled)) {
        await api.setMedicationReminder(saved.id, { enabled: remOn, local_time: remTime });
      }
      await qc.invalidateQueries({ queryKey: keys.medications });
      haptic.success();
      back();
    } catch {
      showToast(t.common.saveError);
      setSaving(false);
    }
  };

  useMainButton({ text: t.common.save, onClick: () => void save(), enabled: !!name.trim(), loading: saving });

  const toggleArchive = async () => {
    if (!med) return;
    await api.updateMedication(med.id, { archived: !med.archived });
    await qc.invalidateQueries({ queryKey: keys.medications });
    back();
  };

  return (
    <main className="screen with-main">
      <p className="h-xl">{med ? t.kit.editTitle : t.kit.newTitle}</p>
      <Card className="formcol">
        <label htmlFor="med-name">{t.kit.name}</label>
        <input id="med-name" className="field" value={name} maxLength={80} onChange={(e) => setName(e.target.value)} />
        <label htmlFor="med-dose">{t.kit.dose}</label>
        <input id="med-dose" className="field" value={dose} maxLength={80} placeholder={t.kit.dosePlaceholder}
          onChange={(e) => setDose(e.target.value)} />
      </Card>
      <p className="lab">{t.kit.kind}</p>
      <SingleChips
        ariaLabel={t.kit.kind}
        allowEmpty={false}
        options={KINDS.map((k) => ({ value: k, label: t.kit.kinds[k] }))}
        value={kind}
        onChange={(k) => {
          if (!k) return;
          setKind(k);
          setLimit(defaultLimit(k));
        }}
      />
      {kind !== 'preventive' ? (
        <Card className="formcol" >
          <div className="inp">
            <label htmlFor="med-limit">{t.kit.limit}</label>
            <input id="med-limit" type="number" inputMode="numeric" min={1} max={31} value={limit ?? ''}
              onChange={(e) => setLimit(e.target.value ? Math.max(1, Math.min(31, +e.target.value)) : null)} />
          </div>
          <p className="hint" style={{ margin: 0 }}>{t.kit.limitHint}</p>
        </Card>
      ) : (
        <Card>
          <div className="row">
            <span className="grow">{t.kit.remind}</span>
            <Toggle on={remOn} label={t.kit.remind} onChange={setRemOn} />
          </div>
          {remOn && (
            <div className="inp">
              <label htmlFor="med-rem">{t.kit.remindTime}</label>
              <input id="med-rem" type="time" value={remTime} onChange={(e) => setRemTime(e.target.value || '09:00')} />
            </div>
          )}
        </Card>
      )}
      {med && (
        <button type="button" className="btn danger" onClick={() => void toggleArchive()}>
          {med.archived ? t.kit.unarchive : t.kit.archive}
        </button>
      )}
      {toast}
    </main>
  );
}

export function KitEdit() {
  const { id } = useParams();
  const nav = useNavigate();
  const q = useMedications();
  useBackButton(() => nav(-1));
  if (id === 'new') return <Form med={null} />;
  const med = q.data?.find((m) => m.id === Number(id));
  if (med) return <Form key={med.id} med={med} />;
  return (
    <main className="screen">
      <Query q={q}>{() => <p className="hint">{t.common.loadError}</p>}</Query>
    </main>
  );
}
