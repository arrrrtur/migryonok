// Тихий режим (ТЗ 4.4): всегда тёмный, без анимаций и мелкого текста. Каждое действие сразу
// пишет в текущий приступ; если приступа нет, он создаётся при первом действии.
import { useEffect, useRef, useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { api } from '../api/client';
import { diary } from '../api/diary';
import { refreshDiary, useAttack, useMe, useMedications, useToday } from '../api/hooks';
import type { Attack, Medication } from '../api/types';
import { Mascot } from '../components/Mascot';
import { PainSlider } from '../components/PainSlider';
import { quiet, QUIET_PAIN_MAX } from '../design/tokens';
import { t } from '../i18n/ru';
import { newClientId } from '../lib/id';
import { painVar } from '../lib/pain';
import { currentPain } from '../lib/readings';
import { serverId } from '../lib/outbox';
import { isOngoing } from '../lib/span';
import { formatDuration, hhmm, inTz, now } from '../lib/time';
import { useBackButton } from '../telegram/buttons';
import { haptic, setChromeColor, setVerticalSwipe } from '../telegram/init';

/** Лекарство для кнопки «Принял …»: последнее принятое обезболивающее, иначе первое. */
function pickMed(meds: Medication[]): Medication | null {
  const pain = meds.filter((m) => !m.archived && m.kind !== 'preventive');
  const taken = pain.filter((m) => m.last_taken_at).sort((a, b) => b.last_taken_at!.localeCompare(a.last_taken_at!));
  return taken[0] ?? pain[0] ?? null;
}

/** Повторное нажатие «Принял» раньше этого срока — случайное. */
const SECOND_PILL_MS = 60_000;

const Icon = {
  pill: <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="9" width="18" height="7" rx="3.5" /><path d="M12 9v7" /></svg>,
  moon: <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9z" /></svg>,
  check: <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12l5 5L20 7" /></svg>,
};

function QuietScreen({ initial, tz, med }: { initial: Attack | null; tz: string; med: Medication | null }) {
  const nav = useNavigate();
  const [attack, setAttack] = useState<Attack | null>(initial);
  const [value, setValue] = useState(initial ? currentPain(initial) : 6);
  const [tookText, setTookText] = useState<string | null>(null);
  const [restText, setRestText] = useState<string | null>(null);
  const [over, setOver] = useState(false);
  const [, tick] = useState(0);
  const pending = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [error, setError] = useState(false);
  const creating = useRef<Promise<Attack> | null>(null);
  // client_id приступа: повтор после потерянного ответа не создаёт вторую запись.
  const attackKey = useRef(newClientId());
  const tookAt = useRef(0);
  const busy = useRef(false);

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
      void refreshDiary();
    };
  }, []);

  // Открытый приступ отмечаем как «был тихий режим».
  useEffect(() => {
    // Отметка необязательна: без сети просто не ставится.
    if (initial && initial.id > 0 && !initial.quiet_mode_used) api.updateAttack(initial.id, { quiet_mode_used: true }).catch(() => {});
  }, [initial]);

  /** Текущий приступ; если его нет — создаём с выбранной силой. */
  const ensure = async (): Promise<Attack> => {
    if (attack) return attack;
    creating.current ??= diary.createAttack({
      intensity: value, quiet_mode_used: true, duration_bucket: 'ongoing', client_id: attackKey.current,
    });
    try {
      const a = await creating.current;
      setAttack(a);
      return a;
    } catch (e) {
      creating.current = null; // следующее действие попробует создать приступ снова
      throw e;
    }
  };

  /** Действие с сервером: одно за раз, при сбое — «Не удалось сохранить» и можно повторить. */
  const act = async (fn: () => Promise<void>) => {
    if (busy.current) return;
    busy.current = true;
    try {
      await fn();
      setError(false);
    } catch {
      haptic.error();
      setError(true);
    } finally {
      busy.current = false;
    }
  };

  const onSlide = (v: number) => {
    setValue(v);
    if (pending.current) clearTimeout(pending.current);
    // Сохраняем, когда палец остановился: не каждый шаг становится замером.
    pending.current = setTimeout(() => {
      pending.current = null;
      void (async () => {
        try {
          const a = await ensure();
          if (currentPain(a) !== v) setAttack(await diary.addReading(a, v));
          setError(false);
        } catch {
          setError(true);
        }
      })();
    }, 600);
  };

  const took = () => act(async () => {
    if (!med) {
      nav('/kit/new');
      return;
    }
    if (Date.now() - tookAt.current < SECOND_PILL_MS) return; // дрогнула рука, а не вторая таблетка
    const a = await ensure();
    const i = await diary.addIntake(a.id, med.id);
    tookAt.current = Date.now();
    const at = inTz(i.taken_at, tz);
    haptic.success();
    setTookText(t.quiet.tookDone(med.name, hhmm(at), hhmm(at.plus({ hours: 2 }))));
  });

  const rest = () => act(async () => {
    const a = await ensure();
    const id = serverId(a.id);
    // Напоминание присылает сервер: пока приступ не ушёл, просить некого.
    if (id < 0) throw new Error('quiet: attack is not on the server yet');
    const r = await api.restReminder(id);
    haptic.success();
    setRestText(t.quiet.restDone(hhmm(inTz(r.fire_at, tz))));
  });

  const finish = () => act(async () => {
    // Приступа нет и ничего не отмечено: записывать нечего, просто выходим.
    if (!attack && !creating.current && !pending.current) {
      nav('/', { replace: true });
      return;
    }
    const a = await ensure();
    // Сила, которую только что сдвинули, уходит до конца: после него сервер замер не примет.
    if (pending.current) {
      clearTimeout(pending.current);
      pending.current = null;
      if (currentPain(a) !== value) await diary.addReading(a, value);
    }
    await diary.updateAttack(a, { end: true });
    haptic.success();
    setOver(true);
    setTimeout(() => nav('/', { replace: true }), 1200);
  });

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
          <b className="num" style={{ ['--q-pain' as string]: painVar(Math.min(value, QUIET_PAIN_MAX)) }}>{value}</b>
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
        {error && <p className="qerr" role="alert">{t.quiet.saveError}</p>}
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
  return <QuietScreen initial={initial && isOngoing(initial) ? initial : null} tz={me.data!.tz} med={pickMed(meds.data!)} />;
}

function QuietLoading({ onBack }: { onBack: () => void }) {
  useBackButton(onBack);
  return <main className="quiet no-motion" aria-busy="true" />;
}
