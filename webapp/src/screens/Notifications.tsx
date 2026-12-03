import { useNavigate } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import { keys, useMe, useReminders } from '../api/hooks';
import type { Me, ReminderPatch, ReminderSettings } from '../api/types';
import { Card, Label, Query, Toggle } from '../components/ui';
import { useToast } from '../components/useToast';
import { t } from '../i18n/ru';
import { tzOptions, utcPreview } from '../lib/time';
import { useBackButton } from '../telegram/buttons';
import { askWriteAccess, haptic } from '../telegram/init';

const bit = (i: number) => 1 << i;

function Content({ r, me }: { r: ReminderSettings; me: Me }) {
  const qc = useQueryClient();
  const [toast, showToast] = useToast();
  const daily = r.daily_checkin;

  const patch = async (p: ReminderPatch) => {
    // Оптимистично: экран меняется сразу, сервер пересчитывает next_fire_at.
    qc.setQueryData<ReminderSettings>(keys.reminders, (old) => old && {
      ...old,
      ...p,
      daily_checkin: { ...old.daily_checkin, ...p.daily_checkin },
    } as ReminderSettings);
    try {
      qc.setQueryData(keys.reminders, await api.updateReminders(p));
    } catch {
      showToast(t.common.saveError);
      await qc.invalidateQueries({ queryKey: keys.reminders });
    }
  };

  const changeTz = async (tz: string) => {
    try {
      await api.setTimezone(tz);
      haptic.success();
      await qc.invalidateQueries();
    } catch {
      showToast(t.common.saveError);
    }
  };

  const allowWrite = async () => {
    if (await askWriteAccess()) {
      await api.patchMe({ write_access: true });
      await qc.invalidateQueries({ queryKey: keys.me });
    }
  };

  const p = utcPreview(daily.local_time, r.tz);
  const shift = p.dayShift < 0 ? t.notifications.prevDay : p.dayShift > 0 ? t.notifications.nextDay : '';

  return (
    <>
      {!me.write_access && (
        <div className="notice" role="note">
          {t.notifications.needWrite}
          <button type="button" className="btn ghost" onClick={() => void allowWrite()}>{t.notifications.allowWrite}</button>
        </div>
      )}
      <Label>{t.notifications.daily}</Label>
      <Card>
        <div className="row">
          <span className="grow">{t.notifications.enabled}</span>
          <Toggle on={daily.enabled} label={t.notifications.enabled}
            onChange={(enabled) => void patch({ daily_checkin: { enabled } })} />
        </div>
        <div className="inp">
          <label htmlFor="n-time">{t.notifications.time}</label>
          <input id="n-time" type="time" value={daily.local_time}
            onChange={(e) => e.target.value && void patch({ daily_checkin: { local_time: e.target.value } })} />
        </div>
        <div className="inp">
          <label htmlFor="n-tz">{t.notifications.tz}</label>
          <select id="n-tz" value={r.tz} onChange={(e) => void changeTz(e.target.value)}>
            {tzOptions(r.tz).map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
          </select>
        </div>
        <div className="inp days-row">
          <span>{t.notifications.days}</span>
          <div className="chips days" role="group" aria-label={t.notifications.days}>
            {t.weekdaysShort.map((d, i) => {
              const on = (daily.days_mask & bit(i)) !== 0;
              return (
                <button key={d} type="button" aria-pressed={on} className={`chip small ${on ? 'on' : ''}`}
                  onClick={() => {
                    const mask = daily.days_mask ^ bit(i);
                    if (mask === 0) return; // хотя бы один день
                    haptic.selection();
                    void patch({ daily_checkin: { days_mask: mask } });
                  }}>
                  {d}
                </button>
              );
            })}
          </div>
        </div>
        <div className="utc" aria-live="polite">
          {daily.enabled ? t.notifications.preview(p.local, p.offset, p.utc, shift) : t.notifications.off}
        </div>
      </Card>

      <Label>{t.notifications.other}</Label>
      <Card>
        {([
          ['med_followup', t.notifications.medEffect, t.notifications.medEffectHint],
          ['pressure', t.notifications.pressure, t.notifications.pressureHint],
          ['weekly_summary', t.notifications.weekly, t.notifications.weeklyHint],
          ['checkin_factors', t.notifications.factors, t.notifications.factorsHint],
        ] as const).map(([key, title, hint]) => (
          <div key={key} className="row other">
            <div className="grow">{title}<div className="hint">{hint}</div></div>
            <Toggle on={r[key].enabled} label={title} onChange={(enabled) => void patch({ [key]: { enabled } })} />
          </div>
        ))}
      </Card>
      <p className="hint" style={{ margin: '4px 4px 0' }}>{t.notifications.footer}</p>
      {toast}
    </>
  );
}

export function Notifications() {
  const nav = useNavigate();
  const reminders = useReminders();
  const me = useMe();
  useBackButton(() => nav(-1));
  return (
    <main className="screen">
      <Query q={reminders}>{(r) => (me.data ? <Content r={r} me={me.data} /> : null)}</Query>
    </main>
  );
}
