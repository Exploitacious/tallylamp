import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { programs } from '../guide/programs.svelte';
import { houseSettings } from '../house/settings.svelte';
import { setTaste } from '../taste/say';
import { setSeen } from './acts';
import { api, ApiError } from './client';
import { later } from './later';
import { data } from './resources';
import { marks, notices, session } from './stores.svelte';
import type * as T from './types';

/**
 * Two presses before the server has answered the first. Every request here is slow: it takes effect when the test lets it
 * arrive, and the one sent last is let through first, which is what a first request that is held up looks like.
 */

/** What the server has, by the name of the mark. */
let server: Map<string, boolean | string>;
let air: { what: string; land: () => void }[];
/** Every write that left, in the order it left. */
let sent: string[];
let refuse: string[];

function slow<R>(what: string, apply: () => R) {
  sent.push(what);
  return new Promise<R>((yes, no) =>
    air.push({
      what,
      land: () => (refuse.includes(what) ? no(new ApiError(409, 'no', `Not ${what}.`)) : yes(apply())),
    }),
  );
}
const has =
  <A = void>(name: string, value: boolean | string, answer?: A) =>
  () => {
    server.set(name, value);
    return answer as A;
  };
/** A show's mark replaces those of its episodes. */
const watched = (key: string, on: boolean) => () => {
  for (const k of [...server.keys()]) if (k.startsWith(`seen/${key}/`)) server.delete(k);
  server.set(`seen/${key}`, on);
  return { undo: `s:${key}` };
};

const settle = () => vi.advanceTimersByTimeAsync(0);
/** Lets everything arrive, the newest of what is on its way first. */
async function arrive(): Promise<void> {
  await settle();
  while (air.length) {
    air.pop()!.land();
    await settle();
  }
}
const said = () => notices.items.map((n) => n.say);
const undoIt = (say: string) => notices.items.find((n) => n.say === say)!.action!.run();

beforeEach(() => {
  vi.useFakeTimers();
  server = new Map();
  air = [];
  sent = [];
  refuse = [];
  vi.spyOn(api, 'setFavorite').mockImplementation((k) => slow(`add ${k}`, has(`fav/${k}`, true, { undo: `put:${k}` })));
  vi.spyOn(api, 'unfavorite').mockImplementation((k) =>
    slow(`remove ${k}`, has(`fav/${k}`, false, { undo: `un:${k}` })),
  );
  vi.spyOn(api, 'setWatchlist').mockImplementation((k) =>
    slow(`list ${k}`, has(`listed/${k}`, true, { undo: `put:${k}` })),
  );
  vi.spyOn(api, 'unlist').mockImplementation((k) =>
    slow(`unlist ${k}`, has(`listed/${k}`, false, { undo: `un:${k}` })),
  );
  vi.spyOn(api, 'undo').mockImplementation((id) => slow(`undo ${id}`, () => undefined));
  vi.spyOn(later, 'setSeen').mockImplementation((k, on) => slow(`seen ${k} ${on}`, watched(k, on)));
  marks.clear();
  notices.items = [];
});
afterEach(async () => {
  dispatchEvent(new Event('pageshow'));
  await arrive();
  await vi.advanceTimersByTimeAsync(20_000);
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('two presses on the same mark', () => {
  it('leave the last choice on the server, which is the one shown and the one Undo is for', async () => {
    marks.setListed('m:a', true, 'Harbor');
    marks.setListed('m:a', false, 'Harbor');
    await arrive();
    expect(server.get('listed/m:a'), 'the older press won').toBe(false);
    expect(marks.listed({ key: 'm:a' })).toBe(false);
    expect(said()).toEqual(['Removed Harbor from your watchlist.']);
  });

  it('send the second only when the first is answered, while another mark does not wait', async () => {
    marks.setFavorite('c:a', true, 'Lumen');
    marks.setFavorite('c:a', false, 'Lumen');
    marks.setFavorite('c:b', true, 'Harbor');
    await settle();
    expect(sent).toEqual(['add c:a', 'add c:b']);
    await arrive();
    expect(sent).toEqual(['add c:a', 'add c:b', 'remove c:a']);
  });

  it('do not send a choice that another replaced before it left', async () => {
    marks.setFavorite('c:a', true, 'Lumen');
    marks.setFavorite('c:a', false, 'Lumen');
    marks.setFavorite('c:a', true, 'Lumen');
    await arrive();
    expect(sent, 'the middle press went out all the same').not.toContain('remove c:a');
    expect(server.get('fav/c:a')).toBe(true);
    expect(said()).toEqual(['Added Lumen to Favorites.']);
  });

  it('keep the way back of the removal the server took when the same is pressed again', async () => {
    marks.setFavorite('c:a', false, 'Lumen');
    marks.setFavorite('c:a', true, 'Lumen');
    marks.setFavorite('c:a', false, 'Lumen');
    await arrive();
    expect(sent, 'told twice, the second Undo would give back nothing').toEqual(['remove c:a']);
    undoIt('Removed Lumen from Favorites.');
    await settle();
    expect(sent.at(-1)).toBe('undo un:c:a');
  });

  it('take a rating back when it is taken back', async () => {
    const tell = vi.fn((verdict: string) => has('taste/m:a', verdict, { undo: 't' }));
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (url, init) => {
      const verdict = init!.method === 'PUT' ? 'more' : '';
      await slow(`rate ${verdict}`, tell(verdict));
      return new Response(JSON.stringify({ undo: 't' }), { status: String(url).includes('undo=1') ? 200 : 204 });
    });
    const card = { key: 'm:a', title: 'Harbor' };
    void setTaste(card, 'more');
    void setTaste(card, '');
    await arrive();
    expect(server.get('taste/m:a'), 'the older press won').toBe('');
    expect(marks.taste(card)).toBe('');
    expect(said()).toEqual(['Removed your rating for Harbor.']);
  });
});

describe('a press and its Undo', () => {
  it('do not cross a newer press', async () => {
    marks.setFavorite('c:a', true, 'Lumen');
    await arrive();
    undoIt('Added Lumen to Favorites.');
    marks.setFavorite('c:a', true, 'Lumen'); // and at once, never mind
    await arrive();
    expect(server.get('fav/c:a'), 'the Undo arrived after the newer press').toBe(true);
    expect(marks.fav({ key: 'c:a' })).toBe(true);
  });
});

describe('a refusal of the last press', () => {
  it('goes back to what the server has: the press before it', async () => {
    marks.setListed('m:a', true, 'Harbor');
    marks.setListed('m:a', false, 'Harbor');
    refuse = ['unlist m:a'];
    await arrive();
    expect(server.get('listed/m:a')).toBe(true);
    expect(marks.listed({ key: 'm:a' }), 'what is shown is not what the server has').toBe(true);
    expect(said()).toEqual(['Not unlist m:a.']);
  });
});

describe('a show and one of its episodes', () => {
  it('end as pressed: the whole show watched, then this one not', async () => {
    setSeen('s:a', true, 'Orchard');
    setSeen('s:a/1/1', false, 'Pilot');
    await arrive();
    expect(server.get('seen/s:a/1/1'), 'the mark on the show arrived last and took the episode with it').toBe(false);
    expect(marks.seen({ key: 's:a/1/1' })).toBe(false);
    expect(marks.seen({ key: 's:a/1/2' })).toBe(true);
  });

  it('go back to the episode the server took when the show after it is refused', async () => {
    setSeen('s:a/1/1', true, 'Pilot');
    setSeen('s:a', false, 'Orchard');
    refuse = ['seen s:a false'];
    await arrive();
    expect(marks.seen({ key: 's:a/1/1' })).toBe(true);
    expect(marks.seen({ key: 's:a/1/2' })).toBe(false);
  });

  it('show nothing the server never had, when neither is taken', async () => {
    setSeen('s:a/1/1', true, 'Pilot');
    setSeen('s:a', false, 'Orchard');
    refuse = ['seen s:a/1/1 true', 'seen s:a false'];
    await arrive();
    expect(marks.over.size).toBe(0);
  });
});

describe('a show saved while one of its episodes plays', () => {
  it('shows on the episode, which the server described before', async () => {
    const playing = { key: 's:a/1/2', listed: false };
    marks.setListed('s:a', true);
    expect(marks.listed(playing)).toBe(true);
    await arrive();
    expect(marks.listed(playing)).toBe(true);
    expect(marks.listed({ key: 's:b/1/2', listed: true }), 'what the server said of another').toBe(true);
  });
});

describe('a press that still waits', () => {
  const boot = (id: string) => ({ profile: { id, name: id, kind: 'adult' } }) as unknown as T.Boot;

  it('is sent at once when the page is left', async () => {
    marks.setFavorite('c:a', true, 'Lumen');
    marks.setFavorite('c:a', false, 'Lumen');
    await settle();
    dispatchEvent(new Event('pagehide'));
    expect(sent).toEqual(['add c:a', 'remove c:a']);
  });

  it('is not sent as somebody else', async () => {
    session.boot = boot('sam');
    marks.setFavorite('c:a', true, 'Lumen');
    marks.setFavorite('c:a', false, 'Lumen');
    await settle();
    session.boot = boot('ada');
    await arrive();
    expect(sent).toEqual(['add c:a']);
    expect(said()).toContain("Your change wasn't saved, because the profile changed.");
    session.boot = undefined;
  });
});

describe('a recording asked for and canceled before the answer', () => {
  it('is canceled', async () => {
    data.recordings().put([]);
    const kept = new Set<number>();
    vi.spyOn(later, 'record').mockImplementation((r) =>
      slow('record', () => {
        kept.add(7);
        const card = { key: 'r:7', kind: 'recording', title: r.title };
        return { id: 7, channel: r.channel, start: r.start, stop: r.stop, state: 'scheduled', card } as T.Recording;
      }),
    );
    vi.spyOn(later, 'removeRecording').mockImplementation((id) => slow('cancel', () => void kept.delete(id)));
    const on = { key: 'c:a', name: 'Lumen' };
    const p = { s: 2_000_000_000, e: 2_000_003_600, t: 'Mirror' };
    void programs().record(on, p);
    void programs().unrecord(on, p);
    await arrive();
    expect([...kept], 'it is still recorded').toEqual([]);
    expect(programs().records('c:a', p)).toBe(false);
  });
});

describe('a program saved for later and taken off again at once', () => {
  it('is off the list, and only that is said', async () => {
    vi.spyOn(api, 'library').mockResolvedValue({ programs: [] } as unknown as T.Library);
    vi.spyOn(later, 'saveProgram').mockImplementation((k) => slow(`save ${k}`, has(k, true, { undo: 'p0' })));
    vi.spyOn(later, 'removeProgram').mockImplementation((k) => slow(`drop ${k}`, has(k, false, { undo: 'p1' })));
    const on = { key: 'c:a', name: 'Lumen' };
    const p = { s: 2_000_000_000, e: 2_000_003_600, t: 'Mirror' };
    programs().save(on, p, true);
    programs().save(on, p, false);
    await arrive();
    expect(server.get('c:a@2000000000'), 'the older press won').toBe(false);
    expect(programs().saved('c:a', p.s)).toBe(false);
    expect(said()).toEqual(['Removed Mirror from your watchlist.']);
  });
});

describe('a setting of the household changed twice', () => {
  it('shows the first when the second is refused', async () => {
    data.house().put({ recordDays: 1 } as T.House);
    let had = { recordDays: 1 } as T.House;
    vi.spyOn(later, 'saveHouse').mockImplementation((h) =>
      slow(`days ${h.recordDays}`, () => (had = { ...had, ...h })),
    );
    refuse = ['days 3'];
    void houseSettings.set({ recordDays: 2 });
    void houseSettings.set({ recordDays: 3 });
    await arrive();
    expect(houseSettings.now?.recordDays, 'not what the server has').toBe(had.recordDays);
  });
});
