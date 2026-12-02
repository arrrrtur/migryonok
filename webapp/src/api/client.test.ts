import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('../telegram/init', () => ({
  isMock: false,
  rawInitData: () => 'query_id=old',
  deviceTimezone: () => 'UTC',
}));

const { ApiError, request } = await import('./client');
const client = await import('./client');

function respond(status: number, body: unknown) {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(body), { status })));
}

afterEach(() => vi.unstubAllGlobals());

describe('request: устаревшая initData', () => {
  it('500 не считается устаревшей сессией', async () => {
    respond(500, { error: 'boom' });
    await expect(request('GET', '/me')).rejects.toBeInstanceOf(ApiError);
    expect(client.sessionExpired).toBe(false);
  });

  it('401 помечает сессию устаревшей', async () => {
    respond(401, { error: 'invalid init data' });
    await expect(request('GET', '/me')).rejects.toMatchObject({ status: 401 });
    expect(client.sessionExpired).toBe(true);
  });
});
