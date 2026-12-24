import { useCallback, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { api, POLICY_VERSION } from '../api/client';
import { keys } from '../api/hooks';
import { t } from '../i18n/ru';
import { haptic } from '../telegram/init';
import { PolicySheet } from './Policy';
import { Card } from './ui';

/** Согласие для тех, кто начал дневник до его появления. Записывать можно и до ответа. */
export function ConsentCard({ onError }: { onError: () => void }) {
  const qc = useQueryClient();
  const [policy, setPolicy] = useState(false);
  const [saving, setSaving] = useState(false);
  const close = useCallback(() => setPolicy(false), []);
  const agree = async () => {
    setSaving(true);
    try {
      qc.setQueryData(keys.me, await api.consent(POLICY_VERSION));
      haptic.success();
    } catch {
      setSaving(false);
      onError();
    }
  };
  return (
    <Card className="stack">
      <p className="h">{t.consent.cardTitle}</p>
      <p className="hint muted-p">{t.consent.cardText}</p>
      <button type="button" className="btn" disabled={saving} onClick={() => void agree()}>{t.consent.agree}</button>
      <button type="button" className="btn ghost" onClick={() => setPolicy(true)}>{t.consent.more}</button>
      {policy && <PolicySheet onClose={close} />}
    </Card>
  );
}
