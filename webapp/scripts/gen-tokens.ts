// Генерирует src/design/tokens.css из src/design/tokens.ts.
// Запуск: npm run tokens (Node 23+ сам убирает типы TypeScript).
import { writeFileSync } from 'node:fs';
import { cssVariables } from '../src/design/tokens.ts';

const lines = cssVariables().map(([k, v]) => `  ${k}: ${v};`);
const css = `/* Сгенерировано scripts/gen-tokens.ts из src/design/tokens.ts. Не править руками. */
:root {
${lines.join('\n')}
}
`;

writeFileSync(new URL('../src/design/tokens.css', import.meta.url), css);
console.log(`tokens.css: ${lines.length} variables`);
