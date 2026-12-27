import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { readHouse } from './house';

vi.mock('../api/client', async (load) => ({
  ...(await load<typeof import('../api/client')>()),
  get: async () => ({ items: [{ id: 7, name: 'One', lang: 'en' }] }),
}));

/** A request nobody answers: it ends only when whoever asked calls it off. */
const silent = (_url: unknown, init?: RequestInit) =>
  new Promise<Response>((_done, no) =>
    init?.signal?.addEventListener('abort', () => no(new DOMException('aborted', 'AbortError'))),
  );

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal('fetch', vi.fn(silent));
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('the subtitles the house keeps', () => {
  it('are given up on when their text never comes', async () => {
    const player = { session: { kind: 'film', key: 'm:one' }, setHouse: vi.fn() };
    let outcome = 'waiting';
    void readHouse(player as never).then(
      () => (outcome = 'read'),
      () => (outcome = 'gave up'),
    );
    await vi.advanceTimersByTimeAsync(16_000);
    expect(outcome).toBe('gave up');
    expect(player.setHouse).not.toHaveBeenCalled();
  });
});
