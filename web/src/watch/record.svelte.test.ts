// @vitest-environment happy-dom
/**
 * The player's record menu while only a stretch of the program on screen is booked: "Record" stays, and what stops or goes
 * is named. Its own recording is stopped as before.
 */
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { clearCache } from '../lib/api/cache.svelte';
import { data } from '../lib/api/resources';
import { session } from '../lib/api/stores.svelte';
import type * as T from '../lib/api/types';

const at = (h: number, m = 0) => {
  const d = new Date();
  d.setDate(d.getDate() + 1);
  d.setHours(h, m, 0, 0);
  return d.getTime() / 1000;
};
const program = { s: at(3, 30), e: at(5), t: 'A Cellar in Dunmore Heights' };
vi.mock('../lib/player', () => {
  const card = { key: 'c:a', kind: 'channel', title: 'Lumen' };
  return {
    player: {
      card,
      session: { key: 'c:a', live: true, card },
      program,
      live: { windowStart: program.s - 600 },
      isLive: true,
      textNow: -1,
    },
  };
});
const { partOnly, recordMenu, running } = await import('./record.svelte');
const { default: Buttons } = await import('./Buttons.svelte');

const booked = (title: string, start: number, stop: number, state = 'scheduled') =>
  ({
    id: start,
    channel: 'c:a',
    start,
    stop,
    state,
    ...(state === 'recording' ? { since: start } : {}),
    card: { key: `r:${start}`, kind: 'recording', title },
  }) as T.Recording;
const labels = (list: T.Recording[]) => {
  data.recordings().put(list);
  return recordMenu(running(list)).flatMap((i) => (i && i.label !== 'Save a clip' ? [i.label] : []));
};
afterEach(() => clearCache());

describe("the player's record menu", () => {
  it('offers the whole program beside a stretch of it that runs, and names that one', () => {
    const list = [booked('Last fifteen minutes', at(4, 45), at(5), 'recording')];
    expect(partOnly(running(list)!)).toBe(true);
    expect(labels(list)).toEqual([`Record ${program.t}`, 'Stop recording “Last fifteen minutes”', 'Record series']);
  });
  it('names a stretch that is still to come', () => {
    expect(labels([booked('Last fifteen minutes', at(4, 45), at(5))])).toEqual([
      `Record ${program.t}`,
      'Cancel “Last fifteen minutes”',
      'Record series',
    ]);
  });
  it("stops the program's own recording, before a stretch of it", () => {
    const list = [
      booked('Last fifteen minutes', at(4, 45), at(5), 'recording'),
      booked(program.t, program.s, program.e, 'recording'),
    ];
    expect(partOnly(running(list)!)).toBe(false);
    expect(labels(list)).toEqual([`Stop recording ${program.t}`, 'Record series']);
  });
});

describe("the player's record button", () => {
  // The name begins with the word on it, so that whoever says "Record" gets this button, and the ring says that
  // something of the program is being recorded.
  for (const block of [false, true])
    it(`says and marks that a part is being recorded${block ? ', under the picture of a phone' : ''}`, () => {
      vi.stubGlobal('fetch', () => new Promise(() => {}));
      session.boot = { features: { recording: true } } as T.Bootstrap;
      data.recordings().put([booked('Last fifteen minutes', at(4, 45), at(5), 'recording')]);
      const made = mount(Buttons, { target: document.body, props: { part: 'tools', block } });
      flushSync();
      const button = document.querySelector('[aria-label="Record. Part is being recorded"]');
      expect(button?.classList.contains('part')).toBe(true);
      expect(button?.classList.contains('lit')).toBe(false);
      void unmount(made);
      document.body.innerHTML = '';
      session.boot = undefined;
      vi.unstubAllGlobals();
    });
});
