import { describe, expect, it } from 'vitest';
import { pain, painHsl, painTextHsl } from './tokens';

// hsl → hex, как это делает браузер.
function hslToHex(h: number, s: number, l: number): string {
  s /= 100;
  l /= 100;
  const k = (n: number) => (n + h / 30) % 12;
  const a = s * Math.min(l, 1 - l);
  const f = (n: number) => l - a * Math.max(-1, Math.min(k(n) - 3, Math.min(9 - k(n), 1)));
  return '#' + [f(0), f(8), f(4)].map((x) => Math.round(x * 255).toString(16).padStart(2, '0')).join('');
}

const dist = (a: string, b: string) =>
  Math.max(...[1, 3, 5].map((i) => Math.abs(parseInt(a.slice(i, i + 2), 16) - parseInt(b.slice(i, i + 2), 16))));

describe('шкала боли', () => {
  it('таблица токенов совпадает с painFormula', () => {
    pain.forEach((hex, v) => {
      expect(dist(hslToHex(...painHsl(v)), hex), `pain ${v}`).toBeLessThanOrEqual(2);
    });
  });

  it('от мятного к терракотовому, без красного (hue ≥ 12)', () => {
    expect(painHsl(0)[0]).toBe(150);
    expect(painHsl(10)[0]).toBe(12);
  });

  it('цвет цифры: тот же hue и saturation, lightness 40%', () => {
    const [h, s] = painHsl(7);
    expect(painTextHsl(7)).toEqual([h, s, 40]);
  });
});
