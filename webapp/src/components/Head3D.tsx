// 3D-голова для отметки зон (ТЗ 4.3.1). Порт сцены из макета docs/design/mockups.html на
// @react-three/fiber. Грузится лениво отдельным чанком только на экране записи.
import { useEffect, useMemo, useRef, useState } from 'react';
import { Canvas, useFrame, useThree, type ThreeEvent } from '@react-three/fiber';
import * as THREE from 'three';
import type { Zone, ZoneId } from '../api/types';
import { ui } from '../design/tokens';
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
if(p.z>.3&&p.y<=-.05)return 17.+s;
if(ax>.62&&p.y>-.15&&p.z>-.45)return 7.+s;
if(ax>.55&&p.y<=-.15)return 15.+s;
if(p.z<=-.3)return p.y<-.25?13.+s:11.+s;
return 9.+s;}
`;

/** Деформация сферы в голову: уже по бокам, вытянута, затылок чуть больше. */
function deform(x: number, y: number, z: number): [number, number, number] {
  const k = y < -0.15 ? 1 - (-0.15 - y) * 0.32 : 1;
  return [
    x * 0.8 * k,
    y * 1.1,
    (z < 0 ? z * 1.06 : z * (1 + Math.max(0, -y) * 0.06)) * (y < -0.3 ? 1 - (-0.3 - y) * 0.12 : 1),
  ];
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
        'varying vec3 vU;\nuniform float lv[19];\nuniform float hv;\nuniform vec3 cb;\nuniform vec3 ch;\nuniform vec3 cs;\nuniform vec3 con;\nuniform vec3 cep;\n' +
        GLSL_ZONE +
        sh.fragmentShader.replace(
          'vec4 diffuseColor = vec4( diffuse, opacity );',
          `float z=zone(vU);float l=0.;for(int i=0;i<19;i++){if(abs(float(i)-z)<.5)l=lv[i];}
vec3 col=l>1.5?cep:l>.5?con:(abs(z-hv)<.5?ch:cb);
vec3 nn=normalize(vU);vec3 t1=normalize(cross(nn,vec3(.0001,1.,.0002)));vec3 t2=cross(nn,t1);float ee=.011;
float sm=(zone(nn+t1*ee)!=z||zone(nn-t1*ee)!=z||zone(nn+t2*ee)!=z||zone(nn-t2*ee)!=z)?1.:0.;col=mix(col,cs,sm*.55);
vec4 diffuseColor=vec4(col,opacity);`,
        );
    };
    return m;
  }, [uniforms]);
}

interface SceneProps {
  zones: Zone[];
  hover: ZoneId | null;
  dark: boolean;
  target: React.RefObject<{ rx: number; ry: number }>;
  instant: boolean;
  onPick: (id: ZoneId) => void;
  onHover: (id: ZoneId | null) => void;
}

function Scene({ zones, hover, dark, target, instant, onPick, onHover }: SceneProps) {
  const geometry = useHeadGeometry();
  const uniforms = useMemo(
    () => ({
      lv: { value: new Array(19).fill(0) },
      hv: { value: -1 },
      cb: { value: new THREE.Color() },
      ch: { value: new THREE.Color() },
      cs: { value: new THREE.Color() },
      con: { value: new THREE.Color(ui.zoneOn) },
      cep: { value: new THREE.Color(ui.zoneEpicenter) },
    }),
    [],
  );
  const material = useHeadMaterial(uniforms);
  const feature = useMemo(() => new THREE.MeshStandardMaterial({ roughness: 0.85 }), []);
  const eyeMat = useMemo(() => new THREE.MeshStandardMaterial({ color: ui.headEye, roughness: 0.4 }), []);
  const group = useRef<THREE.Group>(null);
  const invalidate = useThree((s) => s.invalidate);

  useEffect(() => {
    const [base, hi, seam] = dark ? ui.headDark : ui.headLight;
    uniforms.cb.value.set(base);
    uniforms.ch.value.set(hi);
    uniforms.cs.value.set(seam);
    feature.color.set(base);
    // three.js читает uniforms по ссылке: меняем значения на месте.
    uniforms.lv.value.splice(0, ZONE_IDS.length, ...ZONE_IDS.map((id) => zones.find((z) => z.id === id)?.level ?? 0));
    Object.assign(uniforms.hv, { value: hover ? ZONE_IDS.indexOf(hover) : -1 });
    invalidate();
  }, [zones, hover, dark, uniforms, feature, invalidate]);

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
      <group ref={group} position={[0, -0.12, 0]} rotation={[target.current.rx, target.current.ry, 0]}>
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
        <mesh position={[0, -0.1, 1.0]} scale={[0.75, 1.5, 1]} material={feature}>
          <sphereGeometry args={[0.1, 24, 16]} />
        </mesh>
        <mesh position={[0.8, -0.06, -0.05]} scale={[0.35, 1.1, 0.7]} material={feature}>
          <sphereGeometry args={[0.14, 24, 16]} />
        </mesh>
        <mesh position={[-0.8, -0.06, -0.05]} scale={[0.35, 1.1, 0.7]} material={feature}>
          <sphereGeometry args={[0.14, 24, 16]} />
        </mesh>
        <mesh position={[0.27, 0.13, 0.88]} scale={[1, 0.7, 0.55]} material={eyeMat}>
          <sphereGeometry args={[0.085, 16, 12]} />
        </mesh>
        <mesh position={[-0.27, 0.13, 0.88]} scale={[1, 0.7, 0.55]} material={eyeMat}>
          <sphereGeometry args={[0.085, 16, 12]} />
        </mesh>
      </group>
    </>
  );
}

/** Перерисовать кадр снаружи Canvas (после поворота жестом или кнопкой). */
function Invalidator({ tick }: { tick: number }) {
  const invalidate = useThree((s) => s.invalidate);
  useEffect(() => invalidate(), [tick, invalidate]);
  return null;
}

export default function Head3D({ zones, onTap }: { zones: Zone[]; onTap: (id: ZoneId) => void }) {
  const target = useRef({ rx: VIEWS.front[0], ry: -0.55 });
  const [view, setView] = useState<View | null>(null);
  const [hover, setHover] = useState<ZoneId | null>(null);
  const [tip, setTip] = useState<string | null>(null);
  const [tick, setTick] = useState(0);
  const drag = useRef<{ x: number; y: number; rx: number; ry: number; moved: number } | null>(null);
  const dark = document.documentElement.dataset.tgTheme === 'dark';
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
          camera={{ fov: 30, position: [0, 0, 4.9], near: 0.1, far: 50 }}
          gl={{ antialias: true, alpha: true }}
          aria-label={t.head.aria}
          role="img"
        >
          <Invalidator tick={tick} />
          <Scene
            zones={zones}
            hover={hover}
            dark={dark}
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
