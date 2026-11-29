import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { describe, expect, it } from 'vitest';

// Цвета пишем только в токенах. Исключения: сами токены и иллюстрация маскота
// (временная SVG-заготовка, её заменит Rive-анимация).
const ROOT = join(import.meta.dirname, '..');
const ALLOWED = new Set(['design/tokens.ts', 'design/tokens.css', 'components/mascotSvg.ts']);
const COLOR = /#[0-9a-fA-F]{3,8}\b|\b(rgba?|hsla?)\(/;

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((f) => {
    const p = join(dir, f);
    if (statSync(p).isDirectory()) return files(p);
    return /\.(tsx?|css)$/.test(f) && !f.endsWith('.test.ts') ? [p] : [];
  });
}

describe('цвета только из токенов', () => {
  for (const file of files(ROOT)) {
    const rel = relative(ROOT, file);
    if (ALLOWED.has(rel)) continue;
    it(rel, () => {
      const bad = readFileSync(file, 'utf8')
        .split('\n')
        .map((line, i) => [i + 1, line] as const)
        .filter(([, line]) => COLOR.test(line.replace(/\/\/.*$|\/\*.*?\*\//g, '')));
      expect(bad.map(([n, l]) => `${n}: ${l.trim()}`)).toEqual([]);
    });
  }
});
