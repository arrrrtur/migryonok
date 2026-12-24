import { useCallback, useState } from 'react';
import { useNavigate } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api, POLICY_VERSION } from '../api/client';
import { keys, useMe } from '../api/hooks';
import type { MedicationInput } from '../api/types';
import { AddChip } from '../components/AddChip';
import { Mascot } from '../components/Mascot';
import { PolicyPoints, PolicySheet } from '../components/Policy';
import { useToast } from '../components/useToast';
import { t } from '../i18n/ru';
import { painStyle } from '../lib/pain';
import { tzLabel, tzOptions } from '../lib/time';
import { useBackButton, useMainButton } from '../telegram/buttons';
import { askWriteAccess, deviceTimezone, haptic } from '../telegram/init';

/** Популярные лекарства для быстрого выбора (тип и лимит потом правятся в аптечке). */
const POPULAR: (MedicationInput & { label: string })[] = [
  { label: 'Суматриптан 50 мг', name: 'Суматриптан', dose: '50 мг', kind: 'triptan' },
  { label: 'Ибупрофен 400 мг', name: 'Ибупрофен', dose: '400 мг', kind: 'nsaid' },
  { label: 'Парацетамол 500 мг', name: 'Парацетамол', dose: '500 мг', kind: 'analgesic' },
  { label: 'Цитрамон', name: 'Цитрамон', dose: '', kind: 'combination' },
  { label: 'Нурофен', name: 'Нурофен', dose: '200 мг', kind: 'nsaid' },
  { label: 'Золмитриптан', name: 'Золмитриптан', dose: '2,5 мг', kind: 'triptan' },
];

const STEPS = 4;
const CONSENT = 1;

function StepBack({ onBack }: { onBack: () => void }) {
  useBackButton(onBack);
  return null;
}

/** Пример записи: что получится после трёх касаний. */
function Sample() {
  const s = t.onboarding.sample;
  return (
    <figure className="ob-sample">
      <figcaption>{s.caption}</figcaption>
      <div className="row">
        <span className="dot" style={painStyle(s.intensity)}>{s.intensity}</span>
        <div className="grow">
          <b>{s.title}</b>
          <div className="hint">{s.details}</div>
        </div>
      </div>
    </figure>
  );
}

export function Onboarding() {
  const me = useMe();
  const qc = useQueryClient();
  const nav = useNavigate();
  const [toast, showToast] = useToast();
  const [step, setStep] = useState(0);
  const [picked, setPicked] = useState<string[]>([]);
  const [custom, setCustom] = useState<string[]>([]);
  const [time, setTime] = useState('21:00');
  const [tz, setTz] = useState(() => me.data?.device_tz || me.data?.tz || deviceTimezone());
  const [editTz, setEditTz] = useState(false);
  const [saving, setSaving] = useState(false);
  const [policy, setPolicy] = useState(false);
  const closePolicy = useCallback(() => setPolicy(false), []);

  const finish = async () => {
    setSaving(true);
    try {
      const writeAccess = me.data?.write_access || (await askWriteAccess());
      const medications: MedicationInput[] = [
        ...POPULAR.filter((p) => picked.includes(p.label)).map(({ name, dose, kind }) => ({ name, dose, kind })),
        ...custom.map((name) => ({ name, kind: 'other' as const })),
      ];
      const updated = await api.onboarding({ tz, checkin_time: time, write_access: writeAccess, medications, consent_version: POLICY_VERSION });
      qc.setQueryData(keys.me, updated);
      await qc.invalidateQueries();
      haptic.success();
      if (!writeAccess) showToast(t.onboarding.writeAccessDenied);
      nav('/', { replace: true });
    } catch {
      showToast(t.common.saveError);
      setSaving(false);
    }
  };

  useMainButton({
    text: step === STEPS - 1 ? t.onboarding.start : step === CONSENT ? t.onboarding.agree : t.onboarding.next,
    loading: saving,
    onClick: () => {
      if (step < STEPS - 1) {
        haptic.selection();
        closePolicy();
        setStep(step + 1);
      } else {
        void finish();
      }
    },
  });

  const toggle = (label: string) => {
    haptic.selection();
    setPicked((p) => (p.includes(label) ? p.filter((x) => x !== label) : [...p, label]));
  };

  return (
    <main className={`screen with-main ${step === 0 ? 'ob-hello' : ''}`}>
      {step > 0 && <StepBack onBack={() => setStep(step - 1)} />}
      <div className="ob">
        <div className="ob-dots" role="progressbar" aria-valuemin={1} aria-valuemax={STEPS} aria-valuenow={step + 1}
          aria-label={t.onboarding.step(step + 1, STEPS)}>
          {Array.from({ length: STEPS }, (_, i) => <i key={i} className={i <= step ? 'on' : ''} />)}
        </div>

        {step === 0 && (
          <section>
            <Mascot state="happy" />
            <h1>{t.onboarding.helloTitle}</h1>
            <p>{t.onboarding.helloText}</p>
            <Sample />
          </section>
        )}

        {step === CONSENT && (
          <section>
            <h1 className="h-xl">{t.consent.title}</h1>
            <p className="hint lead">{t.consent.text}</p>
            <PolicyPoints />
            <button type="button" className="linkbtn" onClick={() => setPolicy(true)}>{t.consent.full}</button>
            <p className="hint">{t.onboarding.disclaimer}</p>
          </section>
        )}

        {step === 2 && (
          <section>
            <p className="h-xl">{t.onboarding.medsTitle}</p>
            <p className="hint lead">{t.onboarding.medsText}</p>
            <div className="chips">
              {POPULAR.map((p) => (
                <button key={p.label} type="button" aria-pressed={picked.includes(p.label)}
                  className={`chip ${picked.includes(p.label) ? 'on' : ''}`} onClick={() => toggle(p.label)}>
                  {p.label}
                </button>
              ))}
              {custom.map((c) => (
                <button key={c} type="button" aria-pressed="true" className="chip on"
                  onClick={() => setCustom((l) => l.filter((x) => x !== c))}>
                  {c}
                </button>
              ))}
              <AddChip label={t.onboarding.medsOther} placeholder={t.onboarding.medsOtherPrompt}
                maxLength={80} onAdd={(v) => setCustom((l) => (l.includes(v) ? l : [...l, v]))} />
            </div>
          </section>
        )}

        {step === 3 && (
          <section>
            <p className="h-xl">{t.onboarding.timeTitle}</p>
            <p className="hint lead">{t.onboarding.timeText}</p>
            <div className="card">
              <div className="inp">
                <label htmlFor="ob-time">{t.onboarding.time}</label>
                <input id="ob-time" type="time" value={time} onChange={(e) => setTime(e.target.value || '21:00')} />
              </div>
              <div className="inp">
                <span>{t.onboarding.tz}</span>
                {editTz ? (
                  <select aria-label={t.onboarding.tz} value={tz} onChange={(e) => setTz(e.target.value)}>
                    {tzOptions(tz).map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
                  </select>
                ) : (
                  <span>
                    <b>{tzLabel(tz)}</b>{' '}
                    <button type="button" className="linkbtn" onClick={() => setEditTz(true)}>
                      {t.onboarding.tzChange}
                    </button>
                  </span>
                )}
              </div>
            </div>
            <p className="hint">{t.onboarding.tzDetected}</p>
          </section>
        )}
      </div>
      {policy && <PolicySheet onClose={closePolicy} />}
      {toast}
    </main>
  );
}
