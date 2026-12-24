import { describe, expect, it } from 'vitest';
import { HINT_SHARE, pain, quiet, telegramThemes, ui } from './tokens';

type Rgb = [number, number, number];
const rgb = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)) as Rgb;
const mix = (a: string, b: string, share: number) => rgb(a).map((v, i) => v * share + rgb(b)[i] * (1 - share)) as Rgb;

function luminance(c: Rgb) {
  const [r, g, b] = c.map((v) => {
    const x = v / 255;
    return x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: Rgb, b: Rgb) {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

const MIN = 4.5;

describe('контраст текста', () => {
  it('«Болит сейчас»: текст на обоих концах градиента', () => {
    for (const bg of [ui.bigFrom, ui.bigTo]) expect(contrast(rgb(ui.inkOnPain), rgb(bg))).toBeGreaterThanOrEqual(MIN);
  });
  it('цифра силы на всей шкале боли', () => {
    for (const bg of pain) expect(contrast(rgb(ui.inkOnPain), rgb(bg)), bg).toBeGreaterThanOrEqual(MIN);
  });
  it('подписи на фоне карточки и экрана в обеих темах', () => {
    for (const [name, th] of Object.entries(telegramThemes)) {
      const hint = mix(th.hint_color, th.text_color, HINT_SHARE / 100);
      for (const bg of [th.bg_color, th.secondary_bg_color]) {
        expect(contrast(hint, rgb(bg)), `${name} ${bg}`).toBeGreaterThanOrEqual(MIN);
      }
    }
  });
  it('чипы зон', () => {
    expect(contrast(rgb(ui.onBrand), rgb(ui.zoneEpicenter))).toBeGreaterThanOrEqual(MIN);
    expect(contrast(rgb(ui.zoneChipInk), rgb(ui.zoneChip))).toBeGreaterThanOrEqual(MIN);
  });
  it('отметки на 3D-голове отличаются от её цвета яркостью', () => {
    expect(contrast(rgb(ui.zoneOn), rgb(ui.headBase))).toBeGreaterThanOrEqual(3);
    expect(contrast(rgb(ui.zoneEpicenter), rgb(ui.zoneOn))).toBeGreaterThanOrEqual(2);
  });
  it('тихий режим', () => {
    expect(contrast(rgb(quiet.ink), rgb(quiet.bg))).toBeGreaterThanOrEqual(MIN);
    expect(contrast(rgb(quiet.buttonInk), rgb(quiet.button))).toBeGreaterThanOrEqual(MIN);
  });
});
