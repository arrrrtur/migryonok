import { useCallback, useState } from 'react';
import { useNavigate } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import { keys, useMe } from '../api/hooks';
import { useSendReport } from '../api/useSendReport';
import { PolicySheet } from '../components/Policy';
import { Card, Label, Query, Toggle } from '../components/ui';
import { useToast } from '../components/useToast';
import { t } from '../i18n/ru';
import { clearDraft } from '../lib/draft';
import { clearCache } from '../lib/offlineCache';
import { clearOutbox } from '../lib/outbox';
import { tzOptions } from '../lib/time';
import { dropUndo } from '../lib/undo';
import { useBackButton } from '../telegram/buttons';
import { confirmDialog, haptic } from '../telegram/init';

function Cell({ title, hint, busy, onClick }: { title: string; hint: string; busy?: boolean; onClick: () => void }) {
  return (
    <button type="button" className="cell" disabled={busy} aria-busy={busy} onClick={onClick}>
      <div className="grow">
        {title}
        <div className="hint">{hint}</div>
      </div>
      <span className="chev" aria-hidden="true">›</span>
    </button>
  );
}

export function Settings() {
  const me = useMe();
  const qc = useQueryClient();
  const nav = useNavigate();
  const [toast, showToast] = useToast();
  const [policy, setPolicy] = useState(false);
  const closePolicy = useCallback(() => setPolicy(false), []);
  const { sendAll, sending } = useSendReport(showToast);
  useBackButton(() => nav(-1));

  const changeTz = async (tz: string) => {
    try {
      await api.setTimezone(tz);
      await qc.invalidateQueries();
      haptic.success();
    } catch {
      showToast(t.common.saveError);
    }
  };

  const toggleCycle = async (on: boolean) => {
    try {
      qc.setQueryData(keys.me, await api.patchMe({ track_cycle: on }));
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['calendar'] }),
        qc.invalidateQueries({ queryKey: ['stats'] }),
      ]);
    } catch {
      showToast(t.common.saveError);
    }
  };

  const deleteAll = async () => {
    if (!(await confirmDialog(t.settings.deleteConfirm, t.common.delete))) return;
    try {
      await api.deleteMe();
      // На телефоне и в CloudStorage тоже ничего не остаётся: иначе очередь отправит старые записи.
      dropUndo();
      clearOutbox();
      clearDraft();
      qc.clear();
      clearCache();
      showToast(t.settings.deleted);
      nav('/onboarding', { replace: true });
    } catch {
      showToast(t.common.saveError);
    }
  };

  return (
    <main className="screen">
      <h1 className="h-xl">{t.settings.title}</h1>
      <Query q={me}>
        {(m) => (
          <>
            <Card>
              <Cell title={t.settings.notifications} hint={t.settings.notificationsHint} onClick={() => nav('/notifications')} />
            </Card>

            <Card>
              <div className="row">
                <div className="grow">{t.settings.cycle}<div className="hint">{t.settings.cycleHint}</div></div>
                <Toggle on={m.track_cycle} label={t.settings.cycle} onChange={(on) => void toggleCycle(on)} />
              </div>
            </Card>

            {m.tz_mismatch && m.device_tz && (
              <Card>
                <p style={{ margin: '0 0 10px' }}>{t.settings.tzMismatch(m.device_tz)}</p>
                <button type="button" className="btn ghost" onClick={() => void changeTz(m.device_tz!)}>
                  {t.settings.tzAccept}
                </button>
              </Card>
            )}

            <Label>{t.settings.tz}</Label>
            <Card>
              <div className="inp">
                <label htmlFor="set-tz">{t.settings.tz}</label>
                <select id="set-tz" value={m.tz} onChange={(e) => void changeTz(e.target.value)}>
                  {tzOptions(m.tz).map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
                </select>
              </div>
            </Card>

            <Label>{t.settings.data}</Label>
            <Card>
              <Cell title={t.settings.exportAll} hint={sending ? t.settings.exporting : t.settings.exportHint}
                busy={sending !== null} onClick={() => void sendAll()} />
              <Cell title={t.policy.title} hint={t.settings.policyHint} onClick={() => setPolicy(true)} />
            </Card>

            <p className="hint" style={{ margin: '14px 4px' }}>{t.settings.about}</p>
            <button type="button" className="btn danger" onClick={() => void deleteAll()}>
              {t.settings.deleteAll}
            </button>
          </>
        )}
      </Query>
      {policy && <PolicySheet onClose={closePolicy} />}
      {toast}
    </main>
  );
}
