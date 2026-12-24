import { describe, expect, it, vi } from 'vitest';

vi.mock('../telegram/init', () => ({ isMock: false, rawInitData: () => '', deviceTimezone: () => 'UTC' }));
const { describeError } = await import('./errorLog');

describe('журнал ошибок без данных дневника', () => {
  it('убирает заметку, числа и номер записи', () => {
    const e = new SyntaxError('Unexpected token \'б\', "болит слева 7" is not valid JSON at 12, суматриптан');
    e.stack = 'SyntaxError: болит\n    at f (https://x.ru/assets/index-Ab1_c.js:10:25)\n    at https://x.ru/assets/Head3D-9.js:1:2';
    const r = describeError(e, '#/record/1234?outbox=8a3f');
    expect(r).toMatchObject({ name: 'SyntaxError', screen: '/record/N', stack: ['index-Ab1_c.js:10:25', 'Head3D-9.js:1:2'] });
    expect(JSON.stringify(r)).not.toMatch(/[а-яё]|1234|8a3f/i);
  });

  it('не падает на том, что не является ошибкой', () => {
    expect(describeError('болит', '')).toMatchObject({ name: 'Unknown', message: 'string', screen: '/', stack: [] });
  });
});
