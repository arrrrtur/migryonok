import { useEffect, useRef, useState, type RefObject } from 'react';
import { useNavigate } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import { keys, useMidas } from '../api/hooks';
import type { MidasResult, MidasState } from '../api/types';
import { Card, Query } from '../components/ui';
import { useToast } from '../components/useToast';
import { t } from '../i18n/ru';
import { dayMonth, inTz } from '../lib/time';
import { useBackButton, useMainButton } from '../telegram/buttons';
import { haptic } from '../telegram/init';

const COUNT = t.midas.questions.length;
const MAX_DAYS = 92;
const clamp = (v: number) => Math.min(MAX_DAYS, Math.max(0, Math.round(v) || 0));
const dateOf = (localDate: string) => inTz(`${localDate}T12:00:00Z`, 'utc');

function Prev({ r }: { r: MidasResult | undefined }) {
  if (!r) return null;
  return (
    <Card className="midas-prev">
      <p className="hint" style={{ margin: 0 }}>{t.midas.prev}</p>
      <div className="row">
        <span className="grow">{dayMonth(dateOf(r.local_date))}</span>
        <b>{t.midas.points(r.score)}</b>
      </div>
    </Card>
  );
}

/** Шаг назад внутри опросника; false — выйти с экрана. */
type BackStep = RefObject<(() => boolean) | null>;

function Flow({ m, backStepRef }: { m: MidasState; backStepRef: BackStep }) {
  const nav = useNavigate();
  const qc = useQueryClient();
  const [toast, showToast] = useToast();
  const [step, setStep] = useState(0);
  const [answers, setAnswers] = useState<number[]>(() => Array<number>(COUNT).fill(0));
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState<MidasResult | null>(null);

  const value = answers[step];
  const set = (v: number) => setAnswers((a) => a.map((x, i) => (i === step ? clamp(v) : x)));

  const save = async () => {
    setSaving(true);
    try {
      const r = await api.saveMidas(answers);
      await qc.invalidateQueries({ queryKey: keys.midas });
      haptic.success();
      setSaved(r);
    } catch {
      showToast(t.common.saveError);
    } finally {
      setSaving(false);
    }
  };

  const next = () => {
    if (saved) nav(-1);
    else if (step < COUNT - 1) setStep(step + 1);
    else void save();
  };

  useEffect(() => {
    backStepRef.current = () => {
      if (step === 0 || saved) return false;
      setStep(step - 1);
      return true;
    };
  });
  useMainButton({
    text: saved ? t.common.done : step < COUNT - 1 ? t.midas.next : t.midas.save,
    onClick: next,
    loading: saving,
  });

  if (saved) {
    return (
      <>
        <Card className="midas-done">
          <p className="hint" style={{ margin: 0 }}>{t.midas.title}</p>
          <p className="display" aria-live="polite">{t.midas.points(saved.score)}</p>
          <p className="muted-p">{t.midas.saved}</p>
          <p className="hint muted-p">{t.midas.note}</p>
        </Card>
        <Prev r={m.results.find((r) => r.id !== saved.id)} />
      </>
    );
  }

  return (
    <>
      <p className="h-xl" style={{ marginBottom: 2 }}>{t.midas.title}</p>
      <p className="hint" style={{ margin: '0 0 10px' }}>{t.midas.step(step + 1, COUNT)}</p>
      <div className="midas-bar" role="progressbar" aria-valuemin={1} aria-valuemax={COUNT} aria-valuenow={step + 1}>
        <i style={{ width: `${((step + 1) / COUNT) * 100}%` }} />
      </div>
      <Card>
        <p className="h" style={{ marginTop: 0 }}>{t.midas.questions[step]}</p>
        {m.hint.pain_days > 0 && <p className="hint muted-p">{t.midas.hint(m.hint.pain_days)}</p>}
        <div className="midas-step">
          <button type="button" aria-label={t.midas.less} onClick={() => { haptic.selection(); set(value - 1); }}>−</button>
          <label className="midas-val">
            <input type="number" inputMode="numeric" min={0} max={MAX_DAYS} value={value}
              aria-label={t.midas.questions[step]} onChange={(e) => set(Number(e.target.value))} />
            <small>{t.midas.unit(value)}</small>
          </label>
          <button type="button" aria-label={t.midas.more} onClick={() => { haptic.selection(); set(value + 1); }}>+</button>
        </div>
        <p className="hint muted-p">{t.midas.note}</p>
      </Card>
      <Prev r={m.results[0]} />
      {toast}
    </>
  );
}

export function Midas() {
  const nav = useNavigate();
  const midas = useMidas();
  // BackButton на уровне экрана: работает и при ошибке загрузки, а внутри опросника — шаг назад.
  const backStepRef: BackStep = useRef(null);
  useBackButton(() => {
    if (!backStepRef.current?.()) nav(-1);
  });
  return (
    <main className="screen with-main">
      <Query q={midas}>{(m) => <Flow m={m} backStepRef={backStepRef} />}</Query>
    </main>
  );
}
