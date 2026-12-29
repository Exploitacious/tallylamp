import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Results } from '../api/types';
import { invalidate } from '../api/cache.svelte';
import { ApiError } from '../api/client';
import { Finder } from './finder.svelte';

/** A server that answers when it is told to. */
const h = vi.hoisted(() => ({ search: vi.fn(), tune: vi.fn() }));
vi.mock('../api/client', async (real) => {
  const mod = await real<typeof import('../api/client')>();
  return { ...mod, api: { ...mod.api, search: h.search, tune: h.tune } };
});
let answers: Record<string, { ok: (r?: Partial<Results>) => void; fail: () => void }>;
const flush = () => vi.advanceTimersByTimeAsync(0);

beforeEach(() => {
  vi.useFakeTimers();
  answers = {};
  invalidate('search');
  h.tune.mockResolvedValue([]);
  h.search.mockImplementation(
    (q: string) =>
      new Promise((ok, no) => {
        answers[q] = {
          ok: (r = {}) => ok({ query: q, groups: [], tookUs: 1, ...r }),
          fail: () => no(new ApiError(0, 'unreachable', 'Nobody answers.')),
        };
      }),
  );
});
afterEach(() => {
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe('typing', () => {
  it('keeps the last answer until a newer one is here, and drops one that comes too late', async () => {
    const f = new Finder();
    f.type('d1');
    f.type('d1u');
    await flush();
    answers['d1u']!.ok();
    await flush();
    expect(f.answers?.q).toBe('d1u');
    expect(f.current).toBe(true);
    answers['d1']!.ok();
    await flush();
    expect(f.answers?.q).toBe('d1u');
    f.type('d1un');
    expect(f.current).toBe(false);
    expect(f.found?.query).toBe('d1u'); // still on screen
  });

  it('asks for a channel by its number only when it can be one', async () => {
    const f = new Finder();
    f.type('0000');
    await flush();
    answers['0000']!.ok();
    await flush();
    f.type('105');
    await flush();
    expect(h.tune.mock.calls.map((c) => c[0] as string)).toEqual(['105']);
  });

  it('skips the letters in between on a slow connection', async () => {
    const f = new Finder();
    for (const q of ['e1', 'e1a', 'e1as', 'e1ast']) f.type(q);
    await flush();
    expect(h.search.mock.calls.map((c) => c[0] as string)).toEqual(['e1', 'e1a']);
    await vi.advanceTimersByTimeAsync(500);
    expect(f.slow).toBe(true);
    answers['e1']!.ok();
    await flush();
    expect(h.search).toHaveBeenLastCalledWith('e1ast', false, expect.anything());
    answers['e1ast']!.ok();
    await flush();
    expect(f.current).toBe(true);
    expect(f.slow).toBe(false);
  });

  it('says what failed and keeps what it had', async () => {
    const f = new Finder();
    f.type('g1');
    await flush();
    answers['g1']!.ok();
    await flush();
    f.type('g1x');
    await flush();
    answers['g1x']!.fail();
    await flush();
    expect(f.error?.message).toBe('Nobody answers.');
    expect(f.answers?.q).toBe('g1');
  });
});

describe('Enter', () => {
  it('waits for the answer to what was typed, however fast it was pressed', async () => {
    const f = new Finder();
    const did: (string | undefined)[] = [];
    f.onenter(() => did.push(f.answers?.q));
    f.type('h1');
    await flush();
    answers['h1']!.ok();
    await flush();
    f.type('h1bo');
    void f.enter();
    await flush();
    expect(did).toEqual([]);
    answers['h1bo']!.ok();
    await flush();
    expect(did).toEqual(['h1bo']);
  });
  it('does nothing for words that changed meanwhile', async () => {
    const f = new Finder();
    const act = vi.fn();
    f.onenter(act);
    f.type('i1');
    void f.enter();
    f.type('i1n');
    await flush();
    answers['i1']!.ok();
    answers['i1n']!.ok();
    await flush();
    expect(act).not.toHaveBeenCalled();
  });
  it('is remembered until there is somebody to do it', async () => {
    const f = new Finder();
    f.type('>stop');
    await f.enter(true);
    const act = vi.fn();
    f.onenter(act);
    expect(act).toHaveBeenCalledWith(true);
  });
});
