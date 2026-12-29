// @vitest-environment happy-dom
/**
 * The player's record menu while only a stretch of the program on screen is booked: "Record" stays, and what stops or goes
 * is named. Its own recording is stopped as before.
 */
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { clearCache } from '../lib/api/cache.svelte';
import { later } from '../lib/api/later';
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
const { player } = await import('../lib/player');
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
  it('says beside stopping one when it ends, not since when it runs', () => {
    const list = [{ ...booked(program.t, program.s, program.e, 'recording'), until: program.e + 300 }];
    data.recordings().put(list);
    const stop = recordMenu(running(list)).find((i) => i && i.label.startsWith('Stop recording'));
    expect(stop && stop.note).toBe("Until 5:05 AM. What's recorded so far is kept");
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
      session.boot = { features: { recording: true } } as T.Boot;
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

describe('a line of the record menu pressed after the next program has begun', () => {
  it('records the program it named', async () => {
    const record = vi.spyOn(later, 'record').mockReturnValue(new Promise(() => undefined));
    const lines = recordMenu(undefined).flatMap((i) => (i ? [i] : []));
    const press = (label: string) => lines.find((i) => i.label === label)!.run!();
    const on = player as { program: typeof program };
    on.program = { s: program.e, e: program.e + 1800, t: 'The next one' };
    press(`Record ${program.t}`);
    press('Record series');
    on.program = program;
    expect(record.mock.calls.map(([r]) => [r.title, r.stop, !!r.series])).toEqual([
      [program.t, program.e, false],
      [program.t, program.e, true],
    ]);
  });
});

describe("the player's record button, of a recording that goes by its channel", () => {
  it('says of one that runs when it ends, its extra minutes included, and of one that waits its hour', () => {
    session.boot = { features: { recording: true } } as T.Boot;
    for (const [since, words] of [
      [at(3, 30), 'Recording Lumen until 5:05 AM'],
      [undefined, 'Waiting to record Lumen at 3:30 AM'],
    ] as const) {
      const card = { key: 'r:1', kind: 'recording', title: 'Lumen', sub: 'Lumen', starts: at(3, 30) };
      const r = { ...booked('Lumen', at(3, 30), at(5), 'recording'), since, until: at(5, 5), card } as T.Recording;
      data.recordings().put([r]);
      const made = mount(Buttons, { target: document.body, props: { part: 'tools' } });
      flushSync();
      const named = [...document.querySelectorAll('button')].map((b) => b.getAttribute('aria-label'));
      expect(named).toContain(words);
      void unmount(made);
      document.body.innerHTML = '';
    }
    session.boot = undefined;
  });
});
