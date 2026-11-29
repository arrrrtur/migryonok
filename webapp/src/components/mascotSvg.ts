// Тигрёнок Мигрёнок. Перенос SVG-заготовки mascot(st, pain) из макета как есть; позже её заменит
// Rive-анимация с тем же интерфейсом компонента: <Mascot state pain />.
// Это иллюстрация, поэтому её палитра живёт здесь, а не в общих токенах (кроме бренд-цветов).
import { brand, ui } from '../design/tokens';
import { t } from '../i18n/ru';

export type MascotState = 'calm' | 'happy' | 'hurt' | 'quiet';

const ART = {
  normal: { fur: brand.tiger, furL: '#ffcf98', fur2: brand.tigerDeep, cream: brand.cream, stripe: brand.stripe, ink: '#3b241a', cheek: '#ff9d93', leaf: brand.leaf, leaf2: '#57994f' },
  quiet: { fur: '#a0745a', furL: '#b48468', fur2: '#7a5644', cream: '#c4b2a3', stripe: '#6b4a3a', ink: '#2e211b', cheek: '#b08070', leaf: '#6f8f6a', leaf2: '#4f6b4b' },
  shadow: '#3a2418', nose: '#e0707a', tongue: '#ff8f8f', white: '#ffffff', spark: '#ffd166', sparkLeaf: '#9fd88a', cloud: '#d7d0e2', zz: '#8f86c4',
};

/** SVG-разметка маскота (порт функции из макета). */
export function mascotSvg(st: MascotState | '', pain: number | undefined, id: string): string {
  const q = st === 'quiet';
  const p = pain != null ? pain : ({ calm: 2, happy: 0, hurt: 8, quiet: 6 } as Record<string, number>)[st];
  const c = q ? ART.quiet : ART.normal;
  const { fur, furL, fur2, cream, stripe, ink, cheek, leaf, leaf2 } = c;
  const dr = q ? 22 : Math.max(0, p - 3) * 4;
  const earP = (x: number, dir: number) => `<path transform="rotate(${dir * dr - dir * 4} ${x} 40)" d="M${x - 11} 40 Q${x - 12} 20 ${x} 19 Q${x + 12} 20 ${x + 11} 40Z"/>`;
  const earIn = (x: number, dir: number) => `<path transform="rotate(${dir * dr - dir * 4} ${x} 40)" d="M${x - 6} 37 Q${x - 6} 26 ${x} 25 Q${x + 6} 26 ${x + 6} 37Z" fill="${cream}"/>`;
  const up = !q && p <= 1;
  const head = '<path d="M23 56 Q21 24 60 23 Q99 24 97 56 Q98 75 86 80 Q74 86 60 85 Q46 86 34 80 Q22 75 23 56Z"/>';
  const body = '<path d="M37 106 Q34 84 60 79 Q86 84 83 106 Q60 111 37 106Z"/>';
  const paws = up
    ? '<ellipse cx="34" cy="86" rx="5.5" ry="8" transform="rotate(-35 34 86)"/><ellipse cx="86" cy="86" rx="5.5" ry="8" transform="rotate(35 86 86)"/>'
    : '<ellipse cx="45" cy="95" rx="5.5" ry="7"/><ellipse cx="75" cy="95" rx="5.5" ry="7"/>';
  const feet = '<ellipse cx="48" cy="106" rx="8" ry="5.2"/><ellipse cx="72" cy="106" rx="8" ry="5.2"/>';
  const tail = 'M82 101 Q104 103 103 85 Q102 75 108 71';
  const sil = earP(31, -1) + earP(89, 1) + body + head + paws + feet;
  let eyes: string;
  let brow = '';
  let mouth: string;
  let tears = '';
  if (q) eyes = `<path d="M38 60 Q44.5 65 51 60M69 60 Q75.5 65 82 60" fill="none" stroke="${ink}" stroke-width="2.6" stroke-linecap="round"/>`;
  else if (p <= 1) eyes = `<path d="M38 61 Q44.5 53 51 61M69 61 Q75.5 53 82 61" fill="none" stroke="${ink}" stroke-width="3" stroke-linecap="round"/>`;
  else if (p <= 6) {
    const sq = p >= 5 ? 1.4 : 0;
    eyes = `<ellipse cx="45" cy="${59 + sq / 2}" rx="5.6" ry="${7 - sq}" fill="${ink}"/><ellipse cx="75" cy="${59 + sq / 2}" rx="5.6" ry="${7 - sq}" fill="${ink}"/><circle cx="47" cy="${56.2 + sq}" r="2.1" fill="${ART.white}"/><circle cx="77" cy="${56.2 + sq}" r="2.1" fill="${ART.white}"/><circle cx="43.4" cy="61.6" r=".9" fill="${ART.white}"/><circle cx="73.4" cy="61.6" r=".9" fill="${ART.white}"/><path d="M39.5 54.5 l-2.6 -1.6M80.5 54.5 l2.6 -1.6" stroke="${ink}" stroke-width="1.4" stroke-linecap="round"/>`;
    if (p >= 4) brow = `<path d="M37 ${48 - (p - 4)} L50 ${50 + (p - 4) * 0.6}M83 ${48 - (p - 4)} L70 ${50 + (p - 4) * 0.6}" stroke="${ink}" stroke-width="2.2" stroke-linecap="round" opacity=".8"/>`;
  } else eyes = `<path d="M38 55 L49 59.5 L38 64M82 55 L71 59.5 L82 64" fill="none" stroke="${ink}" stroke-width="2.8" stroke-linecap="round" stroke-linejoin="round"/>`;
  if (!q && p >= 9) tears = `<path d="M41 66 q-3 7 0 10 q3 -3 0 -10Z" fill="${ui.tear}"/><path d="M79 66 q-3 7 0 10 q3 -3 0 -10Z" fill="${ui.tear}"/>`;
  if (q) mouth = `<ellipse cx="60" cy="73.5" rx="1.8" ry="1.4" fill="${ink}"/>`;
  else if (p <= 1) mouth = `<path d="M54 70 Q60 71 66 70 Q65 78 60 78 Q55 78 54 70Z" fill="${ink}"/><path d="M56.5 75.5 Q60 73.5 63.5 75.5 Q62.5 78 60 78 Q57.5 78 56.5 75.5Z" fill="${ART.tongue}"/>`;
  else if (p <= 3) mouth = `<path d="M55.5 70.5 Q57.8 73.3 60 70.5 Q62.2 73.3 64.5 70.5" fill="none" stroke="${ink}" stroke-width="1.9" stroke-linecap="round"/>`;
  else if (p <= 5) mouth = `<path d="M56 73 Q60 ${73 - (p - 4) * 1.4} 64 73" fill="none" stroke="${ink}" stroke-width="1.9" stroke-linecap="round"/>`;
  else if (p <= 8) mouth = `<path d="M54 74 Q57 71 60 74 Q63 77 66 74" fill="none" stroke="${ink}" stroke-width="1.9" stroke-linecap="round"/>`;
  else mouth = `<path d="M55 77 Q60 69 65 77 Q60 75 55 77Z" fill="${ink}"/>`;
  const wilt = !q && p >= 6;
  const sprout = q
    ? ''
    : wilt
      ? `<path d="M60 24 q1 -7 -2 -10" fill="none" stroke="${leaf2}" stroke-width="2" stroke-linecap="round"/><path d="M58 14 q-10 1 -12 10 q9 0 12 -10Z" fill="${leaf}" stroke="${leaf2}" stroke-width="1.1"/>`
      : `<path d="M60 24 q0 -6 2 -10" fill="none" stroke="${leaf2}" stroke-width="2" stroke-linecap="round"/><path d="M62 14 q8 -6 16 -2 q-6 8 -16 2Z" fill="${leaf}" stroke="${leaf2}" stroke-width="1.1"/><path d="M62 14 q-7 -6 -14 -3 q5 7 14 3Z" fill="${leaf}" stroke="${leaf2}" stroke-width="1.1"/>`;
  const spark = (x: number, y: number, r: number, col: string) => `<path d="M${x} ${y - r}Q${x} ${y} ${x + r} ${y}Q${x} ${y} ${x} ${y + r}Q${x} ${y} ${x - r} ${y}Q${x} ${y} ${x} ${y - r}Z" fill="${col}"/>`;
  let extra = '';
  if (q) extra = `<path d="M34 33 Q60 19 86 33 Q75 44 60 42 Q45 44 34 33Z" fill="${leaf}" stroke="${leaf2}" stroke-width="1.3"/><path d="M38 33 Q60 28 82 33" fill="none" stroke="${leaf2}" stroke-width="1.2"/><text x="93" y="26" font-size="12" font-weight="700" fill="${ART.zz}" font-family="Manrope,Inter,sans-serif">z</text><text x="102" y="16" font-size="9" font-weight="700" fill="${ART.zz}" font-family="Manrope,Inter,sans-serif">z</text>`;
  else if (p <= 1) extra = spark(13, 30, 6, ART.spark) + spark(106, 24, 5, ART.spark) + spark(108, 62, 4, ART.sparkLeaf);
  else if (p >= 7) extra = `<g opacity=".9"><path d="M8 24 q4 -8 12 -6 q4 -6 11 -2 q8 0 7 8 q-2 6 -10 5 h-16 q-7 -1 -4 -5Z" fill="${ART.cloud}"/><path d="M21 34 l-3 7 h5 l-3 7" fill="none" stroke="${brand.terracotta}" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/></g>`;
  else if (p >= 5) extra = `<path d="M95 38 q3 6 0 9 q-3 -3 0 -9Z" fill="${ui.tear}"/>`;
  return `<svg viewBox="0 0 120 120" role="img" aria-label="${t.mascot.aria}"><defs><radialGradient id="${id}" cx=".4" cy=".3" r=".75"><stop offset="0" stop-color="${furL}"/><stop offset=".55" stop-color="${fur}"/><stop offset="1" stop-color="${fur2}"/></radialGradient></defs>
<ellipse cx="60" cy="114" rx="34" ry="4" fill="${ART.shadow}" opacity=".12"/>
<path d="${tail}" fill="none" stroke="${fur2}" stroke-width="8.6" stroke-linecap="round"/>
<g fill="${fur2}" stroke="${fur2}" stroke-width="3.4" stroke-linejoin="round">${sil}</g>
${sprout}
<path d="${tail}" fill="none" stroke="${fur}" stroke-width="5.2" stroke-linecap="round"/><path d="M99 97 l3 -3M103 85 l-4 -1" stroke="${stripe}" stroke-width="2" stroke-linecap="round"/><circle cx="108" cy="71" r="2.8" fill="${stripe}"/>
<g fill="url(#${id})">${earP(31, -1) + earP(89, 1) + body + head + paws}</g>
<g fill="${cream}">${feet}</g>
${earIn(31, -1)}${earIn(89, 1)}
<path d="M49 105 Q48 91 60 89 Q72 91 71 105 Q60 108 49 105Z" fill="${cream}"/>
<path d="M28 64 Q25 73 34 79 Q44 85 53 81 Q46 75 44 68Z" fill="${cream}"/><path d="M92 64 Q95 73 86 79 Q76 85 67 81 Q74 75 76 68Z" fill="${cream}"/><ellipse cx="60" cy="72" rx="11" ry="8.5" fill="${cream}"/>
<path d="M60 25 v6M54 26 q1 4 2.5 6.5M66 26 q-1 4 -2.5 6.5M24 50 q6 0 9 3M24 58 q5 -1 8 1M96 50 q-6 0 -9 3M96 58 q-5 -1 -8 1M40 90 l5 1.5M80 90 l-5 1.5" stroke="${stripe}" stroke-width="2" stroke-linecap="round" fill="none"/>
<ellipse cx="42" cy="36" rx="11" ry="5" fill="${ART.white}" opacity="${q ? 0.06 : 0.18}" transform="rotate(-18 42 36)"/>
<ellipse cx="35" cy="68" rx="5.5" ry="3.2" fill="${cheek}" opacity=".5"/><ellipse cx="85" cy="68" rx="5.5" ry="3.2" fill="${cheek}" opacity=".5"/>
${brow}${eyes}${tears}<path d="M57.5 66 Q60 64.8 62.5 66 Q61.4 68.8 60 69 Q58.6 68.8 57.5 66Z" fill="${ART.nose}"/>${mouth}${extra}</svg>`;
}
