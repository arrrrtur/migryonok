// 3D-голова для отметки зон (ТЗ 4.3.1): круглая, мультяшная, в стиле маскота-тигрёнка.
// Сцена на @react-three/fiber. Грузится лениво отдельным чанком только на экране записи.
import { useEffect, useMemo, useRef, useState } from 'react';
import { Canvas, useFrame, useThree, type ThreeEvent } from '@react-three/fiber';
import * as THREE from 'three';
import type { Zone, ZoneId } from '../api/types';
import { brand, ui } from '../design/tokens';
import { t } from '../i18n/ru';
import { ZONE_IDS, zoneName, zoneOf } from '../lib/zones';

type View = 'front' | 'left' | 'right' | 'back' | 'top';

/** [pitch, yaw] для кнопок быстрого вида. */
const VIEWS: Record<View, [number, number]> = {
  front: [0.12, 0],
  left: [0.12, -Math.PI / 2],
  right: [0.12, Math.PI / 2],
  back: [0.12, Math.PI],
  top: [1.2, 0],
};
const PITCH_MIN = -0.7;
const PITCH_MAX = 1.3;
const DRAG_THRESHOLD = 6;

// Функция зоны на GLSL — те же правила и тот же порядок id, что zoneOf и ZONE_IDS.
const GLSL_ZONE = `
float zone(vec3 p){p=normalize(p);float ax=abs(p.x);float s=p.x>0.?0.:1.;
if(p.y>.8)return 0.;
if(p.z>.5&&p.y>.28)return ax<.14?1.:2.+s;
if(p.z>.7&&p.y>-.05)return ax<.13?4.:5.+s;
if(p.z>.3&&p.y<=-.05)return p.y>-.36?17.+s:21.+s;
if(ax>.55&&p.z<=-.16&&p.z>-.45&&p.y>-.45&&p.y<=.55)return 19.+s;
if(ax>.62&&p.y>-.15&&p.z>-.16)return 7.+s;
if(ax>.55&&p.y<=-.15&&p.z>-.16)return 15.+s;
if(p.y<-.62)return p.z<=-.1?23.+s:21.+s;
if(p.z<=-.3||(p.z<=-.16&&p.y<-.15))return p.y<-.25?13.+s:11.+s;
return 9.+s;}
// Полоски тигрёнка на лбу.
float stripe(vec3 p){if(p.z<.2)return 0.;float ax=abs(p.x);
if(ax<.035*smoothstep(.5,.62,p.y)&&p.y<.93)return 1.;
return abs(ax-.17-(p.y-.6)*.12)<.03*smoothstep(.56,.66,p.y)&&p.y<.86?1.:0.;}
`;

/** Пропорции головы: ширина, высота и сужение к подбородку. */
const SX = 0.9;
const SY = 1.0;
const JAW = 0.15;

/** Деформация сферы в мультяшную голову: чуть овальная, мягкий подбородок. */
function deform(x: number, y: number, z: number): [number, number, number] {
  const k = y < -0.3 ? 1 - (-0.3 - y) * JAW : 1;
  return [x * SX * k, y * SY, z < 0 ? z * 1.04 : z];
}

/** Точка на передней поверхности головы (для деталей лица); out — сдвиг наружу. */
function surf(x: number, y: number, out = 0): [number, number, number] {
  const u = x / SX;
  const w = y / SY;
  return [x, y, Math.sqrt(Math.max(0, 1 - u * u - w * w)) + out];
}

function useHeadGeometry() {
  return useMemo(() => {
    const g = new THREE.SphereGeometry(1, 96, 72);
    const P = g.attributes.position;
    g.setAttribute('u', P.clone());
    for (let i = 0; i < P.count; i++) {
      const [x, y, z] = deform(P.getX(i), P.getY(i), P.getZ(i));
      P.setXYZ(i, x, y, z);
    }
    g.computeVertexNormals();
    return g;
  }, []);
}

function useHeadMaterial(uniforms: Record<string, THREE.IUniform>) {
  return useMemo(() => {
    const m = new THREE.MeshStandardMaterial({ roughness: 0.8 });
    m.onBeforeCompile = (sh) => {
      Object.assign(sh.uniforms, uniforms);
      sh.vertexShader =
        'attribute vec3 u;\nvarying vec3 vU;\n' +
        sh.vertexShader.replace('#include <begin_vertex>', '#include <begin_vertex>\nvU=u;');
      sh.fragmentShader =
        'varying vec3 vU;\nuniform float lv[25];\nuniform float hv;\nuniform vec3 cb;\nuniform vec3 ch;\nuniform vec3 cs;\nuniform vec3 con;\nuniform vec3 cep;\nuniform vec3 cst;\n' +
        GLSL_ZONE +
        sh.fragmentShader.replace(
          'vec4 diffuseColor = vec4( diffuse, opacity );',
          `float z=zone(vU);float l=0.;for(int i=0;i<25;i++){if(abs(float(i)-z)<.5)l=lv[i];}
vec3 nn=normalize(vU);vec3 col=l>1.5?cep:l>.5?con:(abs(z-hv)<.5?ch:cb);if(l<.5)col=mix(col,cst,stripe(nn));
vec3 t1=normalize(cross(nn,vec3(.0001,1.,.0002)));vec3 t2=cross(nn,t1);float ee=.011;
float sm=(zone(nn+t1*ee)!=z||zone(nn-t1*ee)!=z||zone(nn+t2*ee)!=z||zone(nn-t2*ee)!=z)?1.:0.;col=mix(col,l>.5?cb:cs,sm*.5);
vec4 diffuseColor=vec4(col,opacity);`,
        );
    };
    return m;
  }, [uniforms]);
}

interface SceneProps {
  zones: Zone[];
  hover: ZoneId | null;
  target: React.RefObject<{ rx: number; ry: number }>;
  instant: boolean;
  onPick: (id: ZoneId) => void;
  onHover: (id: ZoneId | null) => void;
}

function Scene({ zones, hover, target, instant, onPick, onHover }: SceneProps) {
  const geometry = useHeadGeometry();
  const uniforms = useMemo(
    () => ({
      lv: { value: new Array(25).fill(0) },
      hv: { value: -1 },
      cb: { value: new THREE.Color(ui.headBase) },
      ch: { value: new THREE.Color(ui.headHover) },
      cs: { value: new THREE.Color(ui.headSeam) },
      cst: { value: new THREE.Color(ui.headStripe) },
      con: { value: new THREE.Color(ui.zoneOn) },
      cep: { value: new THREE.Color(ui.zoneEpicenter) },
    }),
    [],
  );
  const material = useHeadMaterial(uniforms);
  const group = useRef<THREE.Group>(null);
  const invalidate = useThree((s) => s.invalidate);

  useEffect(() => {
    // three.js читает uniforms по ссылке: меняем значения на месте.
    uniforms.lv.value.splice(0, ZONE_IDS.length, ...ZONE_IDS.map((id) => zones.find((z) => z.id === id)?.level ?? 0));
    Object.assign(uniforms.hv, { value: hover ? ZONE_IDS.indexOf(hover) : -1 });
    invalidate();
  }, [zones, hover, uniforms, invalidate]);

  useFrame(() => {
    const g = group.current;
    if (!g) return;
    const { rx, ry } = target.current;
    if (instant) {
      g.rotation.set(rx, ry, 0);
      return;
    }
    const dx = rx - g.rotation.x;
    const dy = ry - g.rotation.y;
    if (Math.abs(dx) + Math.abs(dy) < 0.002) {
      g.rotation.set(rx, ry, 0);
      return;
    }
    g.rotation.set(g.rotation.x + dx * 0.18, g.rotation.y + dy * 0.18, 0);
    invalidate(); // следующий кадр, пока не доедем до цели
  });

  const zoneAt = (e: ThreeEvent<PointerEvent | MouseEvent>): ZoneId | null => {
    const f = e.face;
    if (!f) return null;
    const U = geometry.attributes.u;
    let x = 0;
    let y = 0;
    let z = 0;
    for (const i of [f.a, f.b, f.c]) {
      x += U.getX(i);
      y += U.getY(i);
      z += U.getZ(i);
    }
    const l = Math.hypot(x, y, z) || 1;
    return zoneOf(x / l, y / l, z / l);
  };

  return (
    <>
      <hemisphereLight args={[ui.lightSky, ui.lightGround, 0.6 * Math.PI]} />
      <directionalLight position={[-2, 3, 4]} intensity={0.6 * Math.PI} />
      <group ref={group} position={[0, 0.02, 0]} rotation={[target.current.rx, target.current.ry, 0]}>
        <mesh
          geometry={geometry}
          material={material}
          onClick={(e) => {
            if (e.delta > DRAG_THRESHOLD) return;
            e.stopPropagation();
            const id = zoneAt(e);
            if (id) onPick(id);
          }}
          onPointerMove={(e) => {
            if (e.pointerType !== 'mouse') return;
            onHover(zoneAt(e));
          }}
          onPointerOut={() => onHover(null)}
        />
        <Face />
      </group>
    </>
  );
}

type Vec3 = [number, number, number];

function Blob({ at, r, scale, mat, rot = [0, 0, 0] }: { at: Vec3; r: number; scale: Vec3; mat: THREE.Material; rot?: Vec3 }) {
  return (
    <mesh position={at} scale={scale} rotation={rot} material={mat}>
      <sphereGeometry args={[r, 24, 16]} />
    </mesh>
  );
}

/** Дуга-улыбка: половина тора, выпуклостью вниз. */
function Smile({ at, r, mat }: { at: Vec3; r: number; mat: THREE.Material }) {
  return (
    <mesh position={at} rotation={[-0.25, 0, Math.PI]} material={mat}>
      <torusGeometry args={[r, 0.015, 8, 24, Math.PI]} />
    </mesh>
  );
}

/**
 * Мультяшное лицо в стиле маскота: ушки и росток на макушке, большие глаза с бликами, румянец,
 * носик и ротик «ω». Детали не ловят касания — луч проходит до головы и отмечает зону под ними.
 */
function Face() {
  const m = useMemo(
    () => ({
      ear: new THREE.MeshStandardMaterial({ color: ui.headEar, roughness: 0.8 }),
      eye: new THREE.MeshStandardMaterial({ color: ui.headEye, roughness: 0.25 }),
      shine: new THREE.MeshBasicMaterial({ color: ui.headShine }),
      cheek: new THREE.MeshStandardMaterial({ color: ui.headCheek, roughness: 0.9, transparent: true, opacity: 0.75 }),
      nose: new THREE.MeshStandardMaterial({ color: ui.headNose, roughness: 0.5 }),
      inner: new THREE.MeshStandardMaterial({ color: ui.headEarInner, roughness: 0.8 }),
      leaf: new THREE.MeshStandardMaterial({ color: brand.leaf, roughness: 0.6 }),
    }),
    [],
  );
  const noRaycast = useMemo(() => () => null, []);
  const group = useRef<THREE.Group>(null);

  useEffect(() => {
    group.current?.traverse((o) => {
      if (o instanceof THREE.Mesh) o.raycast = noRaycast;
    });
  }, [noRaycast]);

  return (
    <group ref={group}>
      {[1, -1].map((s) => {
        const eye = surf(s * 0.32, 0.06, -0.02);
        return (
          <group key={s}>
            {/* ушки на макушке */}
            <Blob at={[s * SX * 0.62, SY * 0.74, -0.05]} r={0.24} scale={[1, 1, 0.45]} mat={m.ear} rot={[0, 0, -s * 0.5]} />
            <Blob at={[s * SX * 0.62, SY * 0.74, 0.04]} r={0.14} scale={[1, 1, 0.3]} mat={m.inner} rot={[0, 0, -s * 0.5]} />
            {/* уши по бокам — ориентир для зон «висок», «за ухом» и «около уха» */}
            <Blob at={[s * (SX + 0.02), -0.05, -0.05]} r={0.15} scale={[0.4, 1, 0.8]} mat={m.ear} />
            {/* глаза с двумя бликами */}
            <Blob at={eye} r={0.12} scale={[1, 1.2, 0.45]} mat={m.eye} />
            <Blob at={[eye[0] + 0.035, eye[1] + 0.05, eye[2] + 0.05]} r={0.038} scale={[1, 1, 0.5]} mat={m.shine} />
            <Blob at={[eye[0] - 0.03, eye[1] - 0.04, eye[2] + 0.05]} r={0.018} scale={[1, 1, 0.5]} mat={m.shine} />
            {/* румянец */}
            <Blob at={surf(s * 0.52, -0.16, -0.015)} r={0.1} scale={[1.3, 0.75, 0.3]} mat={m.cheek} rot={[0, s * 0.45, 0]} />
            {/* ротик «ω» из двух дуг */}
            <Smile at={surf(s * 0.055, -0.15)} r={0.055} mat={m.eye} />
          </group>
        );
      })}
      <Blob at={surf(0, -0.08, -0.005)} r={0.045} scale={[1.3, 0.8, 0.6]} mat={m.nose} />
      {/* росток, как у тигрёнка */}
      <group position={[0, SY - 0.02, 0]}>
        <mesh position={[0, 0.08, 0]} material={m.leaf}>
          <cylinderGeometry args={[0.02, 0.025, 0.18, 8]} />
        </mesh>
        <Blob at={[0.12, 0.2, 0]} r={0.13} scale={[1, 0.4, 0.6]} mat={m.leaf} rot={[0, 0, 0.35]} />
        <Blob at={[-0.12, 0.2, 0]} r={0.13} scale={[1, 0.4, 0.6]} mat={m.leaf} rot={[0, 0, -0.35]} />
      </group>
    </group>
  );
}

/** Перерисовать кадр снаружи Canvas (после поворота жестом или кнопкой). */
function Invalidator({ tick }: { tick: number }) {
  const invalidate = useThree((s) => s.invalidate);
  useEffect(() => invalidate(), [tick, invalidate]);
  return null;
}

const noop = () => {};

/** Сообщает, что 3D не работает: шейдер не собрался или телефон отнял графический контекст. */
function useFailWatch(onFail: () => void) {
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false; // при уходе с экрана контекст закрываем мы сами
    };
  }, []);
  return ({ gl }: { gl: THREE.WebGLRenderer }) => {
    const fail = () => {
      if (alive.current) onFail();
    };
    gl.debug.onShaderError = () => setTimeout(fail); // вызывается во время рендера сцены
    gl.domElement.addEventListener('webglcontextlost', fail);
  };
}

/** Поворот миниатюры: в три четверти спереди или сзади. */
const miniTarget = (side: 'front' | 'back') => ({ rx: VIEWS.front[0], ry: side === 'back' ? Math.PI + 0.55 : -0.55 });

/** Миниатюра для свёрнутого «Где болит»: те же зоны, без вращения и касаний. */
export function Head3DMini({ zones, side, onFail }: { zones: Zone[]; side: 'front' | 'back'; onFail: () => void }) {
  // Сторону задаёт key у родителя: при смене миниатюра монтируется заново.
  const target = useRef(miniTarget(side));
  const watch = useFailWatch(onFail);
  return (
    <div className="h3c mini" aria-hidden="true">
      <Canvas frameloop="demand" dpr={[1, 2]} camera={{ fov: 30, position: [0, 0, 4.6], near: 0.1, far: 50 }}
        gl={{ antialias: true, alpha: true }} onCreated={watch}>
        <Scene zones={zones} hover={null} target={target} instant onPick={noop} onHover={noop} />
      </Canvas>
    </div>
  );
}

export default function Head3D({ zones, onTap, onFail }: { zones: Zone[]; onTap: (id: ZoneId) => void; onFail: () => void }) {
  const watch = useFailWatch(onFail);
  const target = useRef({ rx: VIEWS.front[0], ry: -0.55 });
  const [view, setView] = useState<View | null>(null);
  const [hover, setHover] = useState<ZoneId | null>(null);
  const [tip, setTip] = useState<string | null>(null);
  const [tick, setTick] = useState(0);
  const drag = useRef<{ x: number; y: number; rx: number; ry: number; moved: number } | null>(null);
  const reduced = useMemo(() => window.matchMedia('(prefers-reduced-motion: reduce)').matches, []);
  const [instant, setInstant] = useState(reduced);

  const go = (v: View) => {
    const [x, y0] = VIEWS[v];
    const ry = target.current.ry;
    const y = y0 + Math.round((ry - y0) / (2 * Math.PI)) * 2 * Math.PI; // кратчайший поворот
    target.current = { rx: x, ry: y };
    setInstant(reduced);
    setView(v);
    setTick((n) => n + 1);
  };

  const level = (id: ZoneId) => zones.find((z) => z.id === id)?.level ?? 0;
  const describe = (id: ZoneId, lv: number) => `${zoneName(id)}${lv ? ' · ' + t.head.levels[lv] : ''}`;
  const isTouch = useMemo(() => window.matchMedia('(pointer: coarse)').matches, []);

  return (
    <>
      <div
        className="h3c"
        onPointerDown={(e) => {
          drag.current = { x: e.clientX, y: e.clientY, ...target.current, moved: 0 };
        }}
        onPointerMove={(e) => {
          const d = drag.current;
          if (!d) return;
          const dx = e.clientX - d.x;
          const dy = e.clientY - d.y;
          d.moved = Math.max(d.moved, Math.abs(dx) + Math.abs(dy));
          if (d.moved > DRAG_THRESHOLD) {
            target.current = {
              ry: d.ry + dx * 0.012,
              rx: Math.max(PITCH_MIN, Math.min(PITCH_MAX, d.rx + dy * 0.01)),
            };
            setInstant(true);
            setView(null);
            setTick((n) => n + 1);
          }
        }}
        onPointerUp={() => (drag.current = null)}
        onPointerCancel={() => (drag.current = null)}
        onPointerLeave={() => (drag.current = null)}
      >
        <Canvas
          frameloop="demand"
          dpr={[1, 2]}
          camera={{ fov: 30, position: [0, 0, 5.4], near: 0.1, far: 50 }}
          gl={{ antialias: true, alpha: true }}
          onCreated={watch}
          aria-label={t.head.aria}
          role="img"
        >
          <Invalidator tick={tick} />
          <Scene
            zones={zones}
            hover={hover}
            target={target}
            instant={instant}
            onHover={(id) => {
              setHover(id);
              setTip(id ? describe(id, level(id)) : null);
            }}
            onPick={(id) => {
              const next = (level(id) + 1) % 3;
              onTap(id);
              setTip(`${zoneName(id)} · ${next ? t.head.levels[next] : t.head.removed}`);
            }}
          />
        </Canvas>
        <span className="h3tip" aria-live="polite">
          {tip ?? (isTouch ? t.head.tipTouch : t.head.tipMouse)}
        </span>
      </div>
      <div className="views" role="group" aria-label={t.head.viewsAria}>
        {(Object.keys(VIEWS) as View[]).map((v) => (
          <button key={v} type="button" className={view === v ? 'on' : ''} aria-pressed={view === v} onClick={() => go(v)}>
            {t.head.views[v]}
          </button>
        ))}
      </div>
    </>
  );
}
