// Тихий режим (ТЗ 4.4): всегда тёмный, без анимаций и мелкого текста. Каждое действие сразу
// пишет в текущий приступ; если приступа нет, он создаётся при первом действии.
import { useEffect, useRef, useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { api } from '../api/client';
import { invalidateDiary, useAttack, useMe, useMedications, useToday } from '../api/hooks';
import type { Attack, Medication } from '../api/types';
import { Mascot } from '../components/Mascot';
import { PainSlider } from '../components/PainSlider';
import { quiet } from '../design/tokens';
import { t } from '../i18n/ru';
import { formatDuration, hhmm, inTz, now } from '../lib/time';
import { useBackButton } from '../telegram/buttons';
import { haptic, setChromeColor, setVerticalSwipe } from '../telegram/init';

/** Лекарство для кнопки «Принял …»: последнее принятое обезболивающее, иначе первое. */
function pickMed(meds: Medication[]): Medication | null {
  const pain = meds.filter((m) => !m.archived && m.kind !== 'preventive');
  const taken = pain.filter((m) => m.last_taken_at).sort((a, b) => b.last_taken_at!.localeCompare(a.last_taken_at!));
  return taken[0] ?? pain[0] ?? null;
}

const Icon = {
  pill: <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="9" width="18" height="7" rx="3.5" /><path d="M12 9v7" /></svg>,
  moon: <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9z" /></svg>,
  check: <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12l5 5L20 7" /></svg>,
};

function QuietScreen({ initial, tz, med }: { initial: Attack | null; tz: string; med: Medication | null }) {
  const nav = useNavigate();
  const [attack, setAttack] = useState<Attack | null>(initial);
  const [value, setValue] = useState(initial?.intensity ?? 6);
  const [tookText, setTookText] = useState<string | null>(null);
  const [restText, setRestText] = useState<string | null>(null);
  const [over, setOver] = useState(false);
  const [, tick] = useState(0);
  const pending = useRef<ReturnType<typeof setTimeout> | null>(null);
  const creating = useRef<Promise<Attack> | null>(null);

  useBackButton(() => nav('/', { replace: true }));

  useEffect(() => {
    setChromeColor(quiet.bg);
    setVerticalSwipe(false);
    const id = setInterval(() => tick((n) => n + 1), 60_000);
    return () => {
      setChromeColor(null);
      setVerticalSwipe(true);
      clearInterval(id);
      if (pending.current) clearTimeout(pending.current);
      void invalidateDiary();
    };
  }, []);

  // Открытый приступ отмечаем как «был тихий режим».
  useEffect(() => {
    if (initial && !initial.quiet_mode_used) void api.updateAttack(initial.id, { quiet_mode_used: true });
  }, [initial]);

  /** Текущий приступ; если его нет — создаём с выбранной силой. */
  const ensure = async (): Promise<Attack> => {
    if (attack) return attack;
    creating.current ??= api.createAttack({ intensity: value, quiet_mode_used: true, duration_bucket: 'ongoing' });
    const a = await creating.current;
    setAttack(a);
    return a;
  };

  const onSlide = (v: number) => {
    setValue(v);
    if (pending.current) clearTimeout(pending.current);
    // Сохраняем, когда палец остановился: не каждый шаг становится точкой журнала.
    pending.current = setTimeout(() => {
      void (async () => {
        const a = await ensure();
        if (a.intensity !== v) setAttack(await api.updateAttack(a.id, { intensity: v }));
      })();
    }, 600);
  };

  const took = async () => {
    if (!med) {
      nav('/kit/new');
      return;
    }
    const a = await ensure();
    const i = await api.addIntake(a.id, { medication_id: med.id });
    const at = inTz(i.taken_at, tz);
    haptic.success();
    setTookText(t.quiet.tookDone(med.name, hhmm(at), hhmm(at.plus({ hours: 2 }))));
  };

  const rest = async () => {
    const a = await ensure();
    const r = await api.restReminder(a.id);
    haptic.success();
    setRestText(t.quiet.restDone(hhmm(inTz(r.fire_at, tz))));
  };

  const finish = async () => {
    const a = await ensure();
    await api.updateAttack(a.id, { end: true });
    haptic.success();
    setOver(true);
    setTimeout(() => nav('/', { replace: true }), 1200);
  };

  const lasts = attack ? formatDuration(now().diff(inTz(attack.started_at, tz)).toMillis()) : null;

  return (
    <main className="quiet no-motion">
      <div className="qwrap">
        <div className="qtop">
          <span>{t.quiet.title}</span>
          {lasts && !over && <span>{t.quiet.lasts(lasts)}</span>}
        </div>
        <Mascot state={tookText ? 'pill' : restText ? 'sleep' : 'quiet'} pain={tookText || restText ? undefined : value} still className="qm" />
        <div className="qnum">
          <b className="num" style={{ ['--q-pain' as string]: `var(--mg-pain-${value})` }}>{value}</b>
          <span>{t.quiet.now}</span>
          <PainSlider variant="quiet" value={value} onChange={onSlide} ariaLabel={t.quiet.aria} />
          <div className="qt" aria-hidden="true"><span>{t.quiet.min}</span><span>{t.quiet.max}</span></div>
        </div>
        <button type="button" className={`qbtn ${tookText ? 'done' : ''}`} onClick={() => void took()}>
          {Icon.pill}
          <span>{tookText ?? (med ? t.quiet.tookMed(med.name.toLowerCase()) : t.quiet.tookMedGeneric)}</span>
        </button>
        <button type="button" className={`qbtn ${restText ? 'done' : ''}`} disabled={!!restText || over}
          onClick={() => void rest()}>
          {Icon.moon}
          <span>{restText ?? t.quiet.rest}</span>
        </button>
        <button type="button" className={`qbtn ${over ? 'done' : ''}`} disabled={over} onClick={() => void finish()}>
          {Icon.check}
          <span>{over ? t.quiet.overDone : t.quiet.over}</span>
        </button>
      </div>
    </main>
  );
}

export function Quiet() {
  const { id } = useParams();
  const attackId = id ? Number(id) : null;
  const me = useMe();
  const meds = useMedications();
  const today = useToday();
  const attack = useAttack(attackId);
  const nav = useNavigate();

  const ready = me.data && meds.data && (attackId != null ? attack.data : today.data || today.isError);
  if (!ready) {
    return <QuietLoading onBack={() => nav('/', { replace: true })} />;
  }
  const initial = attackId != null ? attack.data! : (today.data?.active_attack ?? null);
  return <QuietScreen initial={initial?.ended_at ? null : initial} tz={me.data!.tz} med={pickMed(meds.data!)} />;
}

function QuietLoading({ onBack }: { onBack: () => void }) {
  useBackButton(onBack);
  return <main className="quiet no-motion" aria-busy="true" />;
}
