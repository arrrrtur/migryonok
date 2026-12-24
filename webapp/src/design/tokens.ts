// Дизайн-токены из макета docs/design/mockups.html («Дизайн-токены для сверки с разработкой»).
// Единственный источник цветов, радиусов и отступов: компоненты берут значения только через
// CSS-переменные из tokens.css (генерируется `npm run tokens`) или через этот модуль.
// Хардкод цветов в компонентах ловит тест src/design/no-hardcoded-colors.test.ts.

export const brand = {
  tiger: '#f7a35c',
  tigerDeep: '#de7d3a',
  cream: '#fff6e8',
  stripe: '#c0652f',
  leaf: '#86c271',
  terracotta: '#e07a5f',
  quietBg: '#0d0b14',
  quietInk: '#b9b2d6',
} as const;

/**
 * Шкала боли 0–10 одним тоном: от кремового через цвет тигрёнка к тёмно-терракотовому (painStops).
 * Зелёного на ней нет: он только у дней без боли.
 */
export const pain = [
  '#f1ebe6', '#fddbb8', '#fccda1', '#fabf8a', '#f9b173', '#f7a35c',
  '#e18c4e', '#cb7540', '#b65e31', '#a04723', '#8a3015',
] as const;

/** Опорные цвета шкалы: сила → цвет, между ними линейно в RGB. 0 — нейтральный. */
export const painStops = { 0: '#ffe9cf', 5: brand.tiger, 10: '#8a3015' } as const;

/** С этой силы фон тёмный, и цифра на нём белая. */
export const PAIN_DARK_FROM = 8;

/** Переменные темы Telegram и фолбэк — светлая тема Telegram (как в макете). */
export const telegram = {
  bg: ['--tg-theme-bg-color', '#ffffff'],
  secondaryBg: ['--tg-theme-secondary-bg-color', '#efeff4'],
  text: ['--tg-theme-text-color', '#000000'],
  hint: ['--tg-theme-hint-color', '#8e8e93'],
  link: ['--tg-theme-link-color', '#2481cc'],
  button: ['--tg-theme-button-color', '#2481cc'],
  buttonText: ['--tg-theme-button-text-color', '#ffffff'],
  separator: ['--tg-theme-section-separator-color', '#e3e3e8'],
} as const;

/** Доля зелёного в заливке дня без боли, остальное — фон темы. */
export const FREE_SHARE = 45;

/** На почти чёрном экране тёмные шаги шкалы не читаются: цифра в тихом режиме дальше не темнеет. */
export const QUIET_PAIN_MAX = 6;

/** Доля цвета подписей темы в --mg-hint, остальное — цвет текста. */
export const HINT_SHARE = 70;

/** themeParams светлой и тёмной темы Telegram из макета: фолбэк вне Telegram и скриншоты. */
export const telegramThemes = {
  light: {
    bg_color: '#ffffff', secondary_bg_color: '#efeff4', text_color: '#000000',
    hint_color: '#8e8e93', link_color: '#2481cc', button_color: '#2481cc',
    button_text_color: '#ffffff', section_separator_color: '#e3e3e8',
    header_bg_color: '#ffffff', bottom_bar_bg_color: '#ffffff',
  },
  dark: {
    bg_color: '#17212b', secondary_bg_color: '#0e1621', text_color: '#f5f5f5',
    hint_color: '#708499', link_color: '#6ab3f3', button_color: '#5288c1',
    button_text_color: '#ffffff', section_separator_color: '#101921',
    header_bg_color: '#17212b', bottom_bar_bg_color: '#17212b',
  },
} as const;

/** Служебные цвета из макета, которых нет в themeParams. */
export const ui = {
  /** Тёмные чернила на светлых шагах шкалы боли (цифры в кружках, календарь). */
  inkOnPain: '#1d1838',
  /** Градиент кнопки «Болит сейчас»; текст на нём — inkOnPain. */
  bigFrom: '#f2a07f',
  bigTo: '#e07a5f',
  onBrand: '#ffffff',
  toggleOn: '#34c759',
  improve: '#2fa860',
  warn: '#ffb020',
  warnInk: '#e08a00',
  pillBar: '#7ea8e0',
  /** Точка «начало месячных» в календаре. */
  cycle: '#d9634a',
  tear: '#8fd0ff',
  /** Зоны головы: выбранная зона и эпицентр. */
  zoneOn: '#b8431f',
  zoneEpicenter: '#5c1410',
  zoneChip: '#fbe3d9',
  zoneChipInk: '#6b2c1c',
  /** Палитра 3D-головы — цвета тигрёнка: база, наведение, границы зон, полоски, уши. */
  headBase: '#ffb25e',
  headHover: '#ffc98d',
  headSeam: '#8a4312',
  headStripe: '#793318',
  headEar: '#fd9126',
  headEye: '#3d1d0c',
  /** Мультяшное лицо 3D-головы: блик в глазах, румянец, носик и внутренняя часть ушек. */
  headShine: '#ffffff',
  headCheek: '#ff9fb2',
  headNose: '#f58ba0',
  headEarInner: '#ffe3c4',
  /** Свет сцены: небо и земля полусферного света. */
  lightSky: '#ffffff',
  lightGround: '#b08a7a',
} as const;

/** Тихий режим: всегда тёмный, независимо от темы Telegram. */
export const quiet = {
  bg: brand.quietBg,
  ink: brand.quietInk,
  muted: '#7d7699',
  faint: '#6f6890',
  button: '#1d1929',
  buttonInk: '#cfc8ec',
  buttonDone: '#2a2346',
  number: '#d98a95',
  thumb: '#2a2346',
} as const;

/** Цвета лекарств в аптечке (иконка и фон), по кругу. */
export const pills = [
  ['#e07a5f', '#fde4dc'],
  ['#2481cc', '#dff1ff'],
  ['#8a7fd6', '#ebe8fb'],
  ['#3fae74', '#e4f6ec'],
  ['#d9a12b', '#fbf0d6'],
] as const;

export const radius = { card: 14, button: 12, chip: 18, bigButton: 18, sheet: 22, input: 8 } as const;
/** Шкала отступов кратна 4: 8 внутри группы, 12 между карточками, 16 до края карточки. */
export const space = { screen: 12, card: 16, gap: 12, chipGap: 8 } as const;
export const touchTarget = 44;
export const slider = {
  height: 48, track: 16, trackRadius: 8, thumb: 40, thumbBorder: 3, quietDim: 'rgba(13,11,20,.5)',
} as const;
export const font = {
  text: "Inter, -apple-system, Roboto, sans-serif",
  display: "Manrope, Inter, -apple-system, Roboto, sans-serif",
} as const;
export const type = {
  numberXL: '800 44px/1 var(--mg-font-display)',
  title: '700 17px/1.25 var(--mg-font-text)',
  body: '400 15px/1.4 var(--mg-font-text)',
  label: '400 13px/1.35 var(--mg-font-text)',
  chip: '500 14px/1.2 var(--mg-font-text)',
  button: '600 16px/1.2 var(--mg-font-text)',
} as const;
export const motion = { default: '200ms ease', quietMode: 'none' } as const;

const kebab = (s: string) => s.replace(/[A-Z]/g, (c) => '-' + c.toLowerCase());

/** Пары «CSS-переменная → значение» для tokens.css. */
export function cssVariables(): [string, string][] {
  const vars: [string, string][] = [];
  for (const [k, [name, fallback]] of Object.entries(telegram)) {
    // Серый подписей в Telegram бледный (контраст 3,3): подмешиваем цвет текста темы.
    const value = `var(${name}, ${fallback})`;
    vars.push([`--mg-${kebab(k)}`, k === 'hint' ? `color-mix(in srgb, ${value} ${HINT_SHARE}%, var(--mg-text))` : value]);
  }
  for (const [k, v] of Object.entries(brand)) vars.push([`--mg-${kebab(k)}`, v]);
  pain.forEach((v, i) => vars.push([`--mg-pain-${i}`, v]));
  pain.forEach((_, i) => vars.push([`--mg-pain-ink-${i}`, i >= PAIN_DARK_FROM ? ui.onBrand : ui.inkOnPain]));
  vars.push(['--mg-free', `color-mix(in srgb, ${brand.leaf} ${FREE_SHARE}%, var(--mg-bg))`]);
  vars.push(['--mg-pain-gradient', `linear-gradient(90deg, ${pain.join(', ')})`]);
  for (const [k, v] of Object.entries(ui)) {
    if (typeof v === 'string') vars.push([`--mg-${kebab(k)}`, v]);
  }
  for (const [k, v] of Object.entries(quiet)) vars.push([`--mg-quiet-${kebab(k)}`, v]);
  pills.forEach(([fg, bg], i) => {
    vars.push([`--mg-pill-${i}`, fg], [`--mg-pill-bg-${i}`, bg]);
  });
  for (const [k, v] of Object.entries(radius)) vars.push([`--mg-radius-${kebab(k)}`, `${v}px`]);
  for (const [k, v] of Object.entries(space)) vars.push([`--mg-space-${kebab(k)}`, `${v}px`]);
  vars.push(['--mg-touch', `${touchTarget}px`]);
  for (const [k, v] of Object.entries(slider)) {
    vars.push([`--mg-slider-${kebab(k)}`, typeof v === 'number' ? `${v}px` : v]);
  }
  vars.push(['--mg-font-text', font.text], ['--mg-font-display', font.display]);
  for (const [k, v] of Object.entries(type)) vars.push([`--mg-type-${kebab(k)}`, v]);
  vars.push(['--mg-motion', motion.default]);
  return vars;
}
