import { describe, expect, it } from 'vitest';
import { hasRedFlag, type RedFlagInput } from './redFlags';

const input = (p: Partial<RedFlagInput>): RedFlagInput => ({ symptoms: [], auraTypes: [], auraDuration: null, ...p });

describe('hasRedFlag', () => {
  it.each([
    ['без симптомов', input({}), false],
    ['тошнота и рвота', input({ symptoms: ['nausea', 'vomiting'] }), false],
    ['нарушение речи', input({ symptoms: ['speech'] }), true],
    ['обычная зрительная аура', input({ symptoms: ['aura'], auraTypes: ['visual'], auraDuration: '5to60m' }), false],
    ['аура дольше часа', input({ symptoms: ['aura'], auraDuration: 'gt60m' }), true],
    ['аура с нарушением речи', input({ symptoms: ['aura'], auraTypes: ['visual', 'speech'] }), true],
    ['подробности без отметки ауры', input({ auraDuration: 'gt60m' }), false],
  ])('%s', (_, v, want) => {
    expect(hasRedFlag(v)).toBe(want);
  });
});
