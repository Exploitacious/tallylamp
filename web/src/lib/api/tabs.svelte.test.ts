import { flushSync } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { removeProgress } from './acts';
import { clearCache } from './cache.svelte';
import { api, BASE } from './client';
import { later } from './later';
import { data } from './resources';
import { marks, notices, session, wire } from './stores.svelte';
import type * as T from './types';

/**
 * Two tabs of one browser are one device to the server, which tells a device nothing of its own writes. So they tell each
 * other: what one wrote, the other reads again, and who is on the device is the same in both.
 */

/** The other tab of the two. */
let other: BroadcastChannel;
let heard: string[];
let here: string;
let stop: (() => void)[];

/** A message between tabs is not on the test's clock: given until it has crossed over. */
const wait = setTimeout; // the clock as it is, taken before the test puts its own in its place
const crossed = () => new Promise((done) => wait(done, 30));
async function arrive(): Promise<void> {
  for (let i = 0; i < 5; i++) await vi.advanceTimersByTimeAsync(0);
  flushSync();
}
const boot = () =>
  ({
    state: 'ready',
    build: 'test',
    now: 1_800_000_000,
    screen: { id: 's1', name: 'Desk' },
    profile: { id: here, name: here, kind: 'adult' },
    catalog: {},
  }) as unknown as T.Boot;
class Quiet {
  addEventListener(): void {}
  close(): void {}
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal('EventSource', Quiet);
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => new Response('{"undo":"press"}', { headers: { 'Content-Type': 'application/json' } })),
  );
  heard = [];
  here = 'sam';
  other = new BroadcastChannel(`tallylamp:${BASE}`);
  other.onmessage = (e: MessageEvent<string>) => heard.push(e.data);
  vi.spyOn(api, 'boot').mockImplementation(async () => boot());
  session.apply(boot());
  marks.clear();
  notices.items = [];
  stop = [wire()];
});
afterEach(async () => {
  await vi.advanceTimersByTimeAsync(20_000);
  stop.forEach((off) => off());
  other.close();
  const { events } = await import('./events.svelte');
  events.stop();
  clearCache();
  session.boot = undefined;
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('two tabs of one device', () => {
  it('tell each other what they wrote, and nothing about what plays in them', async () => {
    await api.setFavorite('c:a');
    await later.relock();
    await later.chooseProfile({ id: 'ada' });
    await later.setLocks('s1', { settings: true });
    await later.command('s2', { do: 'stop' });
    await api.stop('a-session');
    await crossed();
    expect(heard).toEqual(['favorites c:a', 'who', 'who', 'who']);
  });

  it('take the other one’s write over an older press of their own', async () => {
    let fav = false;
    vi.spyOn(api, 'library').mockImplementation(
      async () =>
        ({
          favorites: fav ? [{ key: 'c:a', fav }] : [],
          watchlist: [],
          lists: [],
          programs: [],
          teams: [],
        }) as unknown as T.Library,
    );
    stop.push(
      $effect.root(() => {
        $effect(() => void data.library().data);
      }),
    );
    flushSync();
    await arrive();
    fav = true;
    marks.setFavorite('c:a', true);
    await arrive();
    const card = () => data.library().data!.favorites[0]!;
    const held = card(); // as the player keeps it: not read again
    expect(marks.fav(held)).toBe(true);

    fav = false; // taken off again in the other tab
    other.postMessage('favorites');
    await crossed();
    await arrive();
    expect(marks.fav(held)).toBe(false);
  });

  it('keep a star on a card held since before it, when the other tab writes of another channel', async () => {
    vi.spyOn(api, 'library').mockResolvedValue({
      favorites: [{ key: 'c:a' }, { key: 'c:b' }],
      watchlist: [],
      lists: [],
      programs: [],
      teams: [],
    } as unknown as T.Library);
    const held = { key: 'c:a', fav: false }; // as the player keeps it
    marks.setFavorite('c:a', true);
    await arrive();
    other.postMessage('favorites');
    await crossed();
    await arrive();
    expect(marks.fav(held), 'after another tab wrote').toBe(true);
  });

  it('show what the other one starred on a card that was never pressed here', async () => {
    await later.relock(); // whatever writes is here, as beside a search
    vi.spyOn(api, 'library').mockResolvedValue({
      favorites: [{ key: 'c:a' }],
      watchlist: [{ key: 's:b' }],
      lists: [],
      programs: [],
      teams: [],
    } as unknown as T.Library);
    const found = { key: 'c:a', fav: false }; // an answer of the search
    const show = { key: 's:b', listed: false };
    other.postMessage('favorites c:a');
    other.postMessage('watchlist s:b');
    await crossed();
    await arrive();
    expect(marks.fav(found)).toBe(true);
    expect(marks.listed(show)).toBe(true);
    other.postMessage('watchlist'); // all of it was restored: no name
    await crossed();
    await arrive();
    expect(marks.listed(show)).toBe(true);
  });

  it('are on the same person, and nothing of the one before acts on the next', async () => {
    const forget = vi.spyOn(later, 'forgetProgress').mockResolvedValue(undefined);
    removeProgress('m:1', 'Glass Weather');
    notices.say('Added Lumen to Favorites.', { action: { label: 'Undo', run: () => undefined } });

    here = 'ada'; // chosen in the other tab
    other.postMessage('who');
    await crossed();
    await arrive();
    expect(session.profile?.id).toBe('ada');
    expect(notices.items.map((n) => n.say)).toEqual([]);

    await vi.advanceTimersByTimeAsync(7000); // the time to undo the removal has passed
    await arrive();
    expect(forget).not.toHaveBeenCalled();
    expect(notices.items.map((n) => n.say)).toEqual(["Your change wasn't saved, because the profile changed."]);
  });
});
