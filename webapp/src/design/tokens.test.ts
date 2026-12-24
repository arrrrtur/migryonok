import { describe, expect, it } from 'vitest';
import { pain, painStops } from './tokens';

const rgb = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));

/** Цвет между двумя опорными. */
function between(a: string, b: string, share: number) {
  const [x, y] = [rgb(a), rgb(b)];
  return x.map((v, i) => Math.round(v + (y[i] - v) * share));
}

describe('шкала боли', () => {
  it('таблица токенов совпадает с опорными цветами', () => {
    pain.forEach((hex, v) => {
      if (v === 0) return;
      const want = v <= 5 ? between(painStops[0], painStops[5], v / 5) : between(painStops[5], painStops[10], (v - 5) / 5);
      expect(rgb(hex), `pain ${v}`).toEqual(want);
    });
  });

  it('с каждым шагом темнее, и нигде не зелёная', () => {
    pain.forEach((hex, v) => {
      const [r, g] = rgb(hex);
      expect(r, hex).toBeGreaterThan(g);
      if (v > 1) expect(rgb(hex).reduce((a, b) => a + b), hex).toBeLessThan(rgb(pain[v - 1]).reduce((a, b) => a + b));
    });
  });
});
