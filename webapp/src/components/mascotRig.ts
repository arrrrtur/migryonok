// Движок анимации тигрёнка: управляет слоями mascot.svg (сборка — design/mascot/tools).
// Модель параметрическая: у каждого состояния есть целевые параметры (уши, листик, лапы, цвета,
// амплитуды idle), текущие значения догоняют цели пружиной с критическим затуханием — без
// перелёта и рывков, даже если цель меняется посреди движения. Мордочка меняется через моргание.
// Цвета здесь — палитра иллюстрации, поэтому файл в исключениях no-hardcoded-colors.
//
// TODO(mascot): перенести анимацию в Rive — риг с костями, state machine с входом «боль 0–10»,
// сгибание лап и листика. План — design/mascot/README.md.
import { gsap } from 'gsap';

export type MascotState = 'calm' | 'happy' | 'hurt' | 'quiet' | 'pill' | 'sleep';
export type Face = 'no_pain' | 'light' | 'medium' | 'strong' | 'pill' | 'sleep';

/** Что показывает маскот: боль 0–10 или одно из особых состояний. */
export type Mode = { kind: 'pain'; v: number } | { kind: 'happy' } | { kind: 'pill' } | { kind: 'sleep' };

export function resolveMode(state: MascotState, pain?: number): Mode {
  if (state === 'pill' || state === 'sleep' || state === 'happy') return { kind: state };
  if (pain != null) return { kind: 'pain', v: clampPain(pain) };
  if (state === 'hurt') return { kind: 'pain', v: 8 };
  if (state === 'quiet') return { kind: 'pain', v: 6 };
  return { kind: 'pain', v: 0 };
}

const clampPain = (v: number) => Math.min(10, Math.max(0, Math.round(v)));

/** Границы как у подписей шкалы: 0 — нет боли, 1–3 — лёгкая, 4–6 — средняя, 7–10 — сильная. */
export function faceOf(m: Mode): Face {
  if (m.kind === 'happy') return 'pill';
  if (m.kind !== 'pain') return m.kind;
  return m.v < 1 ? 'no_pain' : m.v < 4 ? 'light' : m.v < 7 ? 'medium' : 'strong';
}

type RGB = [number, number, number];
const hex = (h: string): RGB => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16)) as RGB;
const LEAF = hex('#97BE1A');
const LEAF_SHADE = hex('#7BA20C');

export interface Targets {
  ear: number; lt: number; lal: number; lar: number; lsc: number;
  c1: RGB; c2: RGB; blush: number;
  tilt: number; sway: number; wag: number; wagSpd: number; brPer: number; brAmp: number;
  upL: number; upR: number; hug: number; prop: number;
  drop: number; pain: number; spark: number; zzz: number; bob: number;
}
type Base = Omit<Targets, 'upL' | 'upR' | 'hug' | 'prop' | 'drop' | 'pain' | 'spark' | 'zzz' | 'bob'>;

// Опорные точки шкалы боли; между ними параметры меняются линейно.
const KEYS = [0, 2, 5, 8.5];
const PAIN: { [K in keyof Base]: Base[K][] } = {
  ear: [0, 6, 14, 28], lt: [0, 2, 5, 8], lal: [0, 12, 30, 58], lar: [0, 12, 32, 62], lsc: [1, 1, 0.96, 0.88],
  c1: [LEAF, LEAF, hex('#AEBF3C'), hex('#C9AE45')], c2: [LEAF_SHADE, LEAF_SHADE, hex('#8FA125'), hex('#A3842C')],
  blush: [1, 1, 0.8, 0.45], tilt: [2, 1, 0, 0], sway: [6, 2.5, 1, 0.6], wag: [6, 3, 1.5, 0.4],
  wagSpd: [0.7, 0.4, 0.3, 0.25], brPer: [3.6, 4, 4.2, 3.4], brAmp: [1, 1, 1, 1.3],
};
const PRESET: Record<'happy' | 'pill' | 'sleep', Base> = {
  happy: { ear: 0, lt: 0, lal: -6, lar: -6, lsc: 1.03, c1: LEAF, c2: LEAF_SHADE, blush: 1, tilt: 2, sway: 6, wag: 7, wagSpd: 0.9, brPer: 3.6, brAmp: 1 },
  pill: { ear: 0, lt: 0, lal: -8, lar: -8, lsc: 1.03, c1: LEAF, c2: LEAF_SHADE, blush: 1, tilt: 0, sway: 5, wag: 7, wagSpd: 1, brPer: 3.6, brAmp: 1 },
  sleep: { ear: 10, lt: -5, lal: 22, lar: 14, lsc: 1, c1: LEAF, c2: LEAF_SHADE, blush: 1, tilt: 0, sway: 1, wag: 1, wagSpd: 0.25, brPer: 5.5, brAmp: 1.7 },
};

function lerpVal<T extends number | RGB>(a: T, b: T, t: number): T {
  if (typeof a === 'number') return (a + ((b as number) - a) * t) as T;
  return (a as RGB).map((c, i) => c + ((b as RGB)[i] - c) * t) as T;
}

export function painParam<K extends keyof Base>(name: K, v: number): Base[K] {
  const a = PAIN[name];
  if (v <= KEYS[0]) return a[0];
  for (let i = 1; i < KEYS.length; i++) {
    if (v <= KEYS[i]) return lerpVal(a[i - 1], a[i], (v - KEYS[i - 1]) / (KEYS[i] - KEYS[i - 1]));
  }
  return a[a.length - 1];
}

export function targetsFor(m: Mode): Targets {
  let base: Base;
  if (m.kind === 'pain') {
    base = {} as Base;
    for (const k of Object.keys(PAIN) as (keyof Base)[]) (base as Record<string, unknown>)[k] = painParam(k, m.v);
  } else base = PRESET[m.kind];
  const f = faceOf(m);
  const pill = m.kind === 'pill';
  return {
    ...base,
    upL: f === 'medium' || f === 'strong' ? 1 : 0,
    upR: f === 'strong' ? 1 : 0,
    hug: pill ? 1 : 0,
    prop: pill ? 1 : 0,
    drop: f === 'medium' || f === 'strong' ? 1 : 0,
    pain: f === 'strong' ? 1 : 0,
    spark: m.kind === 'pill' || m.kind === 'happy' ? 1 : 0,
    zzz: m.kind === 'sleep' ? 1 : 0,
    bob: pill ? 1 : 0,
  };
}

// ---------- пружины ----------
// Частота (рад/с) у каждого параметра своя: уши и листик быстрее, амплитуды idle — медленнее.
const OMEGA: Partial<Record<keyof Targets | 'A', number>> = {
  ear: 6, lt: 6, lal: 5.5, lar: 5.5, lsc: 6, c1: 4, c2: 4, blush: 4, tilt: 3, sway: 3, wag: 3, wagSpd: 2.5,
  brPer: 2, brAmp: 2.5, upL: 4.2, upR: 4.2, hug: 4.2, prop: 4.2, drop: 4, pain: 4, spark: 4, zzz: 3, bob: 3, A: 3,
};
type State = Targets & { A: number };
type Vel = { [K in keyof State]: State[K] extends RGB ? RGB : number };

const clone = (s: State): State => ({ ...s, c1: [...s.c1] as RGB, c2: [...s.c2] as RGB });
function zeroVel(): Vel {
  const v = {} as Record<string, unknown>;
  for (const k of Object.keys(OMEGA)) v[k] = 0;
  v.c1 = [0, 0, 0];
  v.c2 = [0, 0, 0];
  return v as Vel;
}

/** Шаг критически задемпфированной пружины: x'' = ω²(T − x) − 2ωx'. */
function springStep(x: number, v: number, target: number, w: number, dt: number): [number, number] {
  const a = w * w * (target - x) - 2 * w * v;
  const nv = v + a * dt;
  return [x + nv * dt, nv];
}

// ---------- лапы ----------
interface Pose { sx: number; sy: number; th: number; len: number }
const DEG = Math.PI / 180;
function pose(s: [number, number], p: [number, number]): Pose {
  const dx = p[0] - s[0], dy = p[1] - s[1];
  let th = Math.atan2(dy, dx) / DEG - 90;
  if (th <= -180) th += 360;
  if (th > 180) th -= 360;
  return { sx: s[0], sy: s[1], th, len: Math.hypot(dx, dy) };
}
// Покой совпадает с нарисованной лапой; «up» — лапа у виска, «hug» — обнимает таблетку.
const ARMS = {
  L: { down: { sx: 392, sy: 852, th: 21.7, len: 154 }, up: pose([392, 852], [215, 505]), hug: pose([350, 885], [470, 975]), mirror: false },
  R: { down: { sx: 803, sy: 852, th: -21.7, len: 154 }, up: pose([803, 852], [980, 505]), hug: pose([845, 885], [735, 955]), mirror: true },
} as const;

const lerp = (a: number, b: number, t: number) => a + (b - a) * t;
const smooth = (a: number, b: number, x: number) => {
  const t = Math.min(1, Math.max(0, (x - a) / (b - a)));
  return t * t * (3 - 2 * t);
};
const mixPose = (a: Pose, b: Pose, t: number): Pose => ({
  sx: lerp(a.sx, b.sx, t), sy: lerp(a.sy, b.sy, t), th: lerp(a.th, b.th, t), len: lerp(a.len, b.len, t),
});

const NS = 'http://www.w3.org/2000/svg';
const ARM_COLORS = { fur: '#FD9126', shade: '#E87014', stripe: '#793318', paw: '#FDEAD0', pawShade: '#F8D7AF', toes: '#E9C59A' };

interface ProcArm {
  g: SVGGElement; shape: SVGPathElement; shade: SVGPathElement; stripes: SVGGElement;
  s1: SVGPathElement; s2: SVGPathElement; paw: SVGEllipseElement; pawC: SVGPathElement; toes: SVGPathElement;
}

function el<K extends keyof SVGElementTagNameMap>(tag: K, attrs: Record<string, string | number>, parent: Element) {
  const e = document.createElementNS(NS, tag);
  for (const k in attrs) e.setAttribute(k, String(attrs[k]));
  parent.appendChild(e);
  return e;
}

function makeArm(parent: Element, clipId?: string): ProcArm {
  const g = el('g', {}, parent);
  const inner = el('g', clipId ? { 'clip-path': `url(#${clipId})` } : {}, g);
  const shape = el('path', { fill: ARM_COLORS.fur }, inner);
  const shade = el('path', { fill: ARM_COLORS.shade }, inner);
  const stripes = el('g', {}, inner);
  const s1 = el('path', { fill: ARM_COLORS.stripe }, stripes);
  const s2 = el('path', { fill: ARM_COLORS.stripe }, stripes);
  const paw = el('ellipse', { fill: ARM_COLORS.paw, rx: 62, ry: 56, cx: 0 }, inner);
  const pawC = el('path', { fill: ARM_COLORS.pawShade }, inner);
  const toes = el('path', { stroke: ARM_COLORS.toes, 'stroke-width': 7, 'stroke-linecap': 'round', fill: 'none' }, inner);
  return { g, shape, shade, stripes, s1, s2, paw, pawC, toes };
}

function drawArm(o: ProcArm, p: Pose, mirror: boolean, alpha: number) {
  o.g.setAttribute('opacity', alpha.toFixed(3));
  if (alpha <= 0.001) return;
  const { sx, sy, th, len: L } = p;
  const w0 = 56, w1 = 50, si = mirror ? 1 : -1;
  o.g.setAttribute('transform', `translate(${sx.toFixed(2)} ${sy.toFixed(2)}) rotate(${th.toFixed(2)})`);
  o.shape.setAttribute('d', `M${-w0} 0 C${-w0} ${-w0} ${w0} ${-w0} ${w0} 0 L${w1} ${L - 10} L${-w1} ${L - 10} Z`);
  o.shade.setAttribute('d', `M${si * w0} 0 L${si * (w0 - 16)} 0 L${si * (w1 - 14)} ${L - 10} L${si * w1} ${L - 10} Z`);
  const stripe = (y: number) => {
    const e = -si * w1;
    return `M${e} ${y - 15} Q${e + si * 34} ${y - 10} ${e + si * 62} ${y + 3} Q${e + si * 34} ${y + 9} ${e} ${y + 15} Z`;
  };
  o.s1.setAttribute('d', stripe(L * 0.3));
  o.s2.setAttribute('d', stripe(L * 0.55));
  o.stripes.setAttribute('opacity', smooth(190, 260, L).toFixed(3));
  o.paw.setAttribute('cy', String(L - 6));
  o.pawC.setAttribute('d', `M-52 ${L + 14} Q0 ${L + 58} 52 ${L + 14} Q0 ${L + 40} -52 ${L + 14} Z`);
  o.toes.setAttribute('d', `M-22 ${L + 24} L-24 ${L + 42} M0 ${L + 28} L0 ${L + 46} M22 ${L + 24} L24 ${L + 42}`);
}

const fmt = (n: number, d = 2) => n.toFixed(d);
const TAU = Math.PI * 2;
const reducedMotion = () => typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;

/** Анимирует один экземпляр mascot.svg. `prefix` — префикс id слоёв этого экземпляра. */
export class MascotRig {
  private mode: Mode;
  private still: boolean;
  private x: State;
  private v: Vel = zeroVel();
  private ph = { br: 0, t: 0, s: 0, w: 0, b: 0, d: 0, z: 0, sp: 0, pl: 0 };
  private face = { close: 0, blink: 0 };
  private faceShown: Face | null = null;
  private faceBusy = false;
  private blinkCall: gsap.core.Tween | null = null;
  private readonly q: (id: string) => SVGGraphicsElement | null;
  private readonly n: Record<string, SVGGraphicsElement | null>;
  private readonly arms: Record<'L' | 'R', { under: ProcArm; over: ProcArm; orig: Element | null; clip: Element | null; sliver: Element | null }>;
  private readonly leafMain: Element[];
  private readonly leafShade: Element[];
  private readonly centers = new Map<Element, [number, number]>();
  private readonly tick = (_t: number, deltaMs: number) => this.frame(deltaMs);

  private readonly svg: SVGSVGElement;

  constructor(svg: SVGSVGElement, prefix: string, mode: Mode, still: boolean) {
    this.svg = svg;
    this.q = (id) => svg.querySelector<SVGGraphicsElement>(`[id="${prefix}${id}"]`);
    const ids = ['char', 'tailRig', 'headRig', 'faceRig', 'earL', 'earR', 'leaf', 'leaf_left_group', 'leaf_right_group', 'blush',
      'propRig', 'eyes', 'fx_sweat_drop', 'sweat_drop', 'fx_pain_lines', 'fx_zzz', 'z_big', 'z_medium', 'z_small',
      'fx_sparkle_left', 'fx_sparkle_right', 'fx_sparkle_pill', 'sparkle_left', 'sparkle_right', 'sparkle_pill'];
    this.n = Object.fromEntries(ids.map((id) => [id, this.q(id)]));
    const side = (s: 'L' | 'R') => ({
      under: makeArm(this.q(`armUnder${s}`)!),
      over: makeArm(this.q(`armOver${s}`)!, `${prefix}clipO${s}`),
      orig: this.q(`armOrig${s}`),
      clip: this.q(`clipO${s}r`),
      sliver: this.q(`sliver${s}`),
    });
    this.arms = { L: side('L'), R: side('R') };
    this.leafMain = [...svg.querySelectorAll('.lf-main')];
    this.leafShade = [...svg.querySelectorAll('.lf-shade')];
    this.mode = mode;
    this.still = still;
    this.x = { ...clone({ ...targetsFor(mode), A: 0 }), A: this.quiet() ? 0 : 1 };
    this.showFace(faceOf(mode), 0);
    this.frame(0);
    gsap.ticker.add(this.tick);
    this.scheduleBlink();
  }

  set(mode: Mode, still: boolean) {
    this.mode = mode;
    this.still = still;
  }

  destroy() {
    gsap.ticker.remove(this.tick);
    this.blinkCall?.kill();
    gsap.killTweensOf(this.face);
  }

  private quiet() {
    return this.still || reducedMotion();
  }

  private target(): State {
    return { ...targetsFor(this.mode), A: this.quiet() ? 0 : 1 };
  }

  private step(T: State, dt: number, snap: boolean) {
    if (snap) {
      this.x = clone(T);
      this.v = zeroVel();
      return;
    }
    const x = this.x as unknown as Record<string, number | RGB>;
    const v = this.v as unknown as Record<string, number | RGB>;
    for (const k of Object.keys(T) as (keyof State)[]) {
      const w = OMEGA[k] ?? 5;
      const t = T[k];
      if (Array.isArray(t)) {
        const xa = x[k] as RGB, va = v[k] as RGB;
        for (let i = 0; i < 3; i++) [xa[i], va[i]] = springStep(xa[i], va[i], t[i], w, dt);
      } else {
        const [nx, nv] = springStep(x[k] as number, v[k] as number, t, w, dt);
        x[k] = nx;
        v[k] = nv;
      }
    }
  }

  private center(e: SVGGraphicsElement): [number, number] {
    let c = this.centers.get(e);
    if (!c) {
      const b = e.getBBox();
      c = [b.x + b.width / 2, b.y + b.height / 2];
      this.centers.set(e, c);
    }
    return c;
  }

  // ---------- мордочка ----------
  private showFace(f: Face, dur: number) {
    for (const g of this.svg.querySelectorAll<SVGGElement>('.fe')) {
      g.setAttribute('opacity', g.dataset.faces!.split(' ').includes(f) ? '1' : '0');
    }
    for (const g of this.svg.querySelectorAll<SVGGElement>('.fb, .fm')) {
      const on = g.dataset.faces!.split(' ').includes(f) ? 1 : 0;
      if (dur) gsap.to(g, { opacity: on, duration: dur, ease: 'sine.inOut', overwrite: true });
      else {
        gsap.killTweensOf(g);
        g.setAttribute('opacity', String(on));
      }
    }
    this.faceShown = f;
  }

  /** Новая мордочка ставится, пока глаза закрыты; очередь не даёт сменам наложиться. */
  private syncFace() {
    const f = faceOf(this.mode);
    if (this.faceBusy || f === this.faceShown) return;
    if (this.quiet()) {
      this.showFace(f, 0);
      return;
    }
    this.faceBusy = true;
    gsap.timeline({ onComplete: () => { this.faceBusy = false; this.syncFace(); } })
      .to(this.face, { close: 1, duration: 0.14, ease: 'sine.in' })
      .add(() => this.showFace(f, 0.28))
      .to(this.face, { close: 0, duration: 0.22, ease: 'sine.out' });
  }

  private scheduleBlink() {
    this.blinkCall = gsap.delayedCall(2.5 + Math.random() * 3, () => {
      const f = this.faceShown;
      if (!this.quiet() && !this.faceBusy && (f === 'no_pain' || f === 'light' || f === 'medium')) {
        gsap.to(this.face, { blink: 1, duration: 0.08, yoyo: true, repeat: 1, ease: 'sine.inOut' });
      }
      this.scheduleBlink();
    });
  }

  // ---------- кадр ----------
  private renderArm(s: 'L' | 'R', up: number, hug: number) {
    const A = ARMS[s], P = this.arms[s];
    const p = mixPose(mixPose(A.down, A.up, Math.max(0, up)), A.hug, Math.max(0, hug));
    const r = Math.min(1, Math.max(0, Math.max(up, hug)));
    // Нарисованная лапа уходит в начале движения, её место занимает процедурная.
    const d = A.down;
    P.orig?.setAttribute('opacity', fmt(1 - smooth(0.1, 0.3, r), 3));
    P.orig?.setAttribute('transform', `translate(${fmt(p.sx - d.sx)} ${fmt(p.sy - d.sy)}) rotate(${fmt(p.th - d.th)} ${d.sx} ${d.sy})`);
    P.sliver?.setAttribute('opacity', fmt(1 - smooth(0.05, 0.3, r), 3));
    drawArm(P.under, p, A.mirror, smooth(0.01, 0.1, r));
    // Нижняя часть лапы рисуется поверх головы, верхняя — под ней.
    P.clip?.setAttribute('y', fmt(p.len * 0.42, 1));
    P.clip?.setAttribute('height', fmt(p.len + 200, 1));
    drawArm(P.over, p, A.mirror, smooth(0.1, 0.3, r));
  }

  private frame(deltaMs: number) {
    const dt = Math.min(deltaMs / 1000, 1 / 30);
    const quiet = this.quiet();
    this.step(this.target(), dt, quiet || deltaMs === 0);
    const X = this.x, n = this.n, ph = this.ph, A = X.A;
    ph.br += (dt * TAU) / X.brPer; ph.t += (dt * TAU) / 4.2; ph.s += (dt * TAU) / 2.6; ph.w += dt * TAU * X.wagSpd;
    ph.b += (dt * TAU) / 1.5; ph.d += dt / 2.4; ph.z += dt / 3.2; ph.sp += (dt * TAU) / 1.6; ph.pl += (dt * TAU) / 1.8;

    const br = Math.sin(ph.br) * A * X.brAmp;
    const bob = X.bob * A * 14 * (0.5 - 0.5 * Math.cos(ph.b));
    n.char?.setAttribute('transform', `translate(0 ${fmt(-bob)}) translate(600 1200) scale(${fmt(1 + br * 0.005, 4)} ${fmt(1 - br * 0.01, 4)}) translate(-600 -1200)`);
    n.tailRig?.setAttribute('transform', `rotate(${fmt(X.wag * A * Math.sin(ph.w))} 850 1110)`);
    const tilt = `rotate(${fmt(X.tilt * A * Math.sin(ph.t), 3)} 600 790)`;
    n.headRig?.setAttribute('transform', tilt);
    n.faceRig?.setAttribute('transform', tilt);
    n.earL?.setAttribute('transform', `rotate(${fmt(-X.ear)} 410 330)`);
    n.earR?.setAttribute('transform', `rotate(${fmt(X.ear)} 785 330)`);
    n.leaf?.setAttribute('transform', `rotate(${fmt(X.lt + X.sway * A * Math.sin(ph.s))} 600 185)`);
    n.leaf_left_group?.setAttribute('transform', `rotate(${fmt(-X.lal)} 598 110) translate(598 110) scale(${fmt(X.lsc, 3)}) translate(-598 -110)`);
    n.leaf_right_group?.setAttribute('transform', `rotate(${fmt(X.lar)} 602 110) translate(602 110) scale(${fmt(X.lsc, 3)}) translate(-602 -110)`);
    const rgb = (c: RGB) => `rgb(${c.map((v) => Math.round(v)).join(',')})`;
    const c1 = rgb(X.c1), c2 = rgb(X.c2);
    for (const p of this.leafMain) p.setAttribute('fill', c1);
    for (const p of this.leafShade) p.setAttribute('fill', c2);
    n.blush?.setAttribute('opacity', fmt(X.blush, 3));
    const close = Math.max(this.face.close, this.face.blink);
    n.eyes?.setAttribute('transform', `translate(0 525) scale(1 ${fmt(1 - 0.94 * close, 3)}) translate(0 -525)`);

    this.renderArm('L', X.upL, X.hug);
    this.renderArm('R', X.upR, X.hug);
    const pg = smooth(0.35, 0.8, X.prop);
    n.propRig?.setAttribute('opacity', fmt(pg, 3));
    n.propRig?.setAttribute('transform', `translate(600 985) scale(${fmt(0.6 + 0.4 * pg, 3)}) translate(-600 -985)`);

    // Капля пота скользит вниз и исчезает, форма не меняется.
    const dp = ph.d % 1;
    const df = A ? smooth(0, 0.15, dp) * (1 - smooth(0.8, 1, dp)) : 1;
    n.fx_sweat_drop?.setAttribute('opacity', fmt(X.drop * (A ? df : 1), 3));
    n.sweat_drop?.setAttribute('transform', `translate(0 ${fmt(A ? dp * 44 : 0, 1)})`);
    n.fx_pain_lines?.setAttribute('opacity', fmt(X.pain * (A ? 0.65 + 0.35 * Math.sin(ph.pl) : 1), 3));
    n.fx_zzz?.setAttribute('opacity', fmt(X.zzz, 3));
    [n.z_big, n.z_medium, n.z_small].forEach((z, i) => {
      if (!z) return;
      if (!A) {
        z.removeAttribute('transform');
        z.setAttribute('opacity', '1');
        return;
      }
      const p = (ph.z + i / 3) % 1;
      z.setAttribute('transform', `translate(${fmt(p * 16, 1)} ${fmt(14 - p * 40, 1)})`);
      z.setAttribute('opacity', fmt(Math.sin(p * Math.PI), 3));
    });
    (['left', 'right', 'pill'] as const).forEach((k, i) => {
      const g = n[`fx_sparkle_${k}`], p = n[`sparkle_${k}`];
      if (!g || !p) return;
      // В «радуется» нет капсулы — искорка у таблетки не нужна.
      g.setAttribute('opacity', fmt(k === 'pill' && this.mode.kind === 'happy' ? 0 : X.spark, 3));
      if (!X.spark) return;
      const [cx, cy] = this.center(p);
      const s = A ? 0.8 + 0.3 * Math.sin(ph.sp + i * 2.1) : 1;
      p.setAttribute('transform', `translate(${cx} ${cy}) scale(${fmt(s, 3)}) translate(${-cx} ${-cy})`);
    });
    this.syncFace();
  }
}
