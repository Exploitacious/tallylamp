// @vitest-environment happy-dom
/**
 * A recording that keeps only a part of a program or a game is never shown as if it kept the whole: it is said by its own
 * name and hours, "Record" stays, and a press that cancels takes what its button named and nothing booked since.
 */
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import GameSheet from '../../events/GameSheet.svelte';
import ProgramSheet from '../../guide/ProgramSheet.svelte';
import Reader from '../../guide/Reader.svelte';
import Schedule from '../../guide/Schedule.svelte';
import { clearCache } from '../api/cache.svelte';
import { ApiError } from '../api/client';
import { later } from '../api/later';
import { data } from '../api/resources';
import { notices } from '../api/stores.svelte';
import type * as T from '../api/types';
import { covers } from './covers';
import { gameMenu, games } from './games.svelte';
import { actsOf, menuOf, programs } from './programs.svelte';

/** Tomorrow by this machine's clock, so that the hours read the same wherever this runs. */
const at = (h: number, m = 0) => {
  const d = new Date();
  d.setDate(d.getDate() + 1);
  d.setHours(h, m, 0, 0);
  return d.getTime() / 1000;
};
const on = { key: 'c:a', name: 'Lumen' };
const p = { s: at(3, 30), e: at(5), t: 'A Cellar in Dunmore Heights' };
let next = 0;
const booked = (title: string, start: number, stop: number, more: Partial<T.Recording> = {}) =>
  ({
    id: ++next,
    channel: on.key,
    start,
    stop,
    state: 'scheduled',
    card: { key: `r:${next}`, kind: 'recording', title },
    ...more,
  }) as T.Recording;
const last = (more: Partial<T.Recording> = {}) => booked('Last fifteen minutes', at(4, 45), at(5), more);

let shown: ReturnType<typeof mount>[] = [];
function show<P extends Record<string, unknown>>(what: Component<P, object, string>, props: P): HTMLElement {
  const target = document.body.appendChild(document.createElement('div'));
  shown.push(mount(what, { target, props }));
  return target;
}
async function settle() {
  for (let i = 0; i < 4; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 5));
  }
  flushSync();
}
const read = (box: Element) => box.textContent!.replace(/\s+/g, ' ');
const has = (...all: T.Recording[]) => data.recordings().put(all);
const labels = () =>
  actsOf(on, p, at(3))
    .filter((a) => a.id.startsWith('record') && a.id !== 'record-series')
    .map((a) => [a.label, a.note].filter(Boolean).join(', '));
const press = (label: string) =>
  actsOf(on, p, at(3))
    .find((a) => a.label === label)!
    .run();

let removed: ReturnType<typeof vi.fn<(id: number, stamp?: string) => Promise<void>>>;
beforeEach(() => {
  vi.stubGlobal('fetch', () => new Promise(() => {}));
  removed = vi.fn(async () => undefined);
  vi.spyOn(later, 'removeRecording').mockImplementation(removed);
});
afterEach(async () => {
  shown.forEach((x) => void unmount(x));
  shown = [];
  await settle();
  document.body.innerHTML = '';
  notices.items = [];
  clearCache();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('what a recording keeps of a program', () => {
  const half = { s: 0, e: 5400, t: 'Porch Hour' };
  for (const [name, from, to, title, want, ofProgram] of [
    ['its own', 0, 90, 'Porch Hour', 'own'],
    ['its own, booked by hand in small letters', 0, 90, 'porch hour', 'own'],
    ['the same hours under another name', 0, 90, 'x', 'all'],
    ['begun an hour late, asked for as the program', 60, 90, 'Porch Hour', 'own', true],
    ['the last fifteen minutes by hand, named after it', 75, 90, 'Porch Hour', 'part'],
    ['the last fifteen minutes', 75, 90, 'x', 'part'],
    ['three minutes in the middle', 40, 43, 'x', 'part'],
    ['all but six minutes', 6, 90, 'x', 'part'],
    ['all but five minutes', 5, 90, 'x', 'all'],
    ['a minute more at each end, by hand', -1, 91, 'x', 'all'],
    ['a whole evening around it', -30, 150, 'x', 'all'],
    ['the one before, shifted a little', -60, 3, 'x', undefined],
    ['the one after', 90, 120, 'x', undefined],
  ] as const)
    it(`${name}: ${want ?? 'nothing'}`, () => {
      expect(covers(booked(title, from * 60, to * 60, { ofProgram: !!ofProgram }), half)).toBe(want);
    });
});

describe('a stretch named after its program', () => {
  it('is a part all the same: "Record" stays, and the cancel says its times', async () => {
    has(booked(p.t, at(4, 45), at(5)));
    expect(programs().records(on.key, p)).toBe(false);
    expect(programs().recordState(on.key, p)).toBe('part');
    expect(labels()).toEqual(['Record', `Cancel “${p.t}”, 4:45 to 5:00 AM`]);
  });
});

describe('a stretch of a program booked by hand', () => {
  it('is marked as a part wherever the program shows, and said by name and hours', async () => {
    has(last());
    const places = {
      sheet: show(ProgramSheet, { open: true, of: { on, p } }),
      schedule: show(Schedule, { on, list: [p], onabout: () => {} }),
      reader: show(Reader, {
        p: { index: 0, channel: on as T.GuideChannel, head: false, cell: { s: p.s, e: p.e, p } },
        items: () => [],
        onopen: () => {},
      }),
    };
    await settle();
    const says = '“Last fifteen minutes” will record 4:45 to 5:00 AM of this.';
    for (const [where, box] of Object.entries(places)) {
      expect(read(box), where).not.toContain('Will be recorded');
      expect(box.querySelector('.record.part'), where).toBeTruthy();
      expect(box.querySelector('.record.scheduled'), where).toBeFalsy();
    }
    expect(read(places.sheet)).toContain(says);
    expect(read(places.reader)).toContain(says);
    expect(labels()).toEqual(['Record', 'Cancel “Last fifteen minutes”, 4:45 to 5:00 AM']);
    expect(programs().records(on.key, p)).toBe(false);
  });

  it('is said while it runs', () => {
    has(last({ state: 'recording', since: at(4, 45) }));
    expect(programs().recordState(on.key, p)).toBe('parting');
    expect(programs().partsSaid(on.key, p)).toEqual(['“Last fifteen minutes” is recording 4:45 to 5:00 AM of this.']);
    expect(labels()).toEqual(['Record', 'Stop and delete “Last fifteen minutes”, 4:45 to 5:00 AM']);
  });

  it('is canceled by its name, and the notice says what went', async () => {
    const part = last();
    has(part);
    press('Cancel “Last fifteen minutes”');
    await settle();
    expect(removed.mock.calls).toEqual([[part.id, undefined]]);
    expect(notices.items.map((n) => n.say)).toEqual(['Canceled “Last fifteen minutes”, 4:45 to 5:00 AM.']);
  });

  it('stays when the whole program is recorded and canceled again', async () => {
    const part = last();
    has(part);
    const whole = booked(p.t, p.s, p.e);
    vi.spyOn(later, 'record').mockResolvedValue(whole);
    press('Record');
    await settle();
    expect(programs().recordState(on.key, p)).toBe('scheduled');
    expect(programs().partsSaid(on.key, p)).toEqual([]);
    expect(labels()).toEqual(['Cancel recording']);
    press('Cancel recording');
    await settle();
    expect(removed.mock.calls).toEqual([[whole.id, undefined]]);
  });

  it('in a booking of more than the program, names that one', async () => {
    has(booked('All night', at(1), at(7)));
    expect(programs().recordState(on.key, p)).toBe('scheduled');
    expect(labels()).toEqual(['Cancel “All night”, 1:00 to 7:00 AM']);
  });

  it('says the hours of another booking where only a button names it: in the reader and on the schedule', async () => {
    has(booked('All night', at(1), at(7)));
    const reader = show(Reader, {
      p: { index: 0, channel: on as T.GuideChannel, head: false, cell: { s: p.s, e: p.e, p } },
      items: () => [],
      onopen: () => {},
    });
    const schedule = show(Schedule, { on, list: [p], onabout: () => {} });
    await settle();
    expect(read(reader)).toContain('“All night” will record 1:00 to 7:00 AM.');
    const cancel = [...reader.querySelectorAll('button')].find((b) => read(b).includes('All night'))!;
    expect(cancel.title).toBe('Cancel “All night”, 1:00 to 7:00 AM');
    expect(schedule.querySelector('[aria-label="Cancel “All night”, 1:00 to 7:00 AM"]')).toBeTruthy();
    // Its own recording is said by the program's hours, which stand there already.
    has(booked(p.t, p.s, p.e, { ofProgram: true }));
    await settle();
    expect(read(reader)).not.toContain('will record');
    expect(schedule.querySelector('[aria-label="Cancel recording"]')).toBeTruthy();
  });
});

describe('a button drawn before somebody else booked it again', () => {
  for (const [where, drawn] of [
    ['the menu', () => menuOf(on, p, at(3)).find((i) => i && i.label === 'Cancel recording')],
    ['the sheet', () => actsOf(on, p, at(3)).find((a) => a.label === 'Cancel recording')],
  ] as const)
    it(`of ${where} takes what it spoke of and not the new booking`, async () => {
      const mine = booked(p.t, p.s, p.e);
      has(mine);
      const button = drawn() as { run: () => void };
      has(booked(p.t, p.s, p.e)); // canceled and booked again elsewhere
      button.run();
      await settle();
      expect(removed.mock.calls).toEqual([[mine.id, undefined]]);
    });
});

describe('a menu left open while the recording was stopped and kept elsewhere', () => {
  const game = {
    key: 'e:ramblers-foxes',
    title: 'Ramblers vs Foxes',
    feeds: [{ channel: on.key, source: 'live:1', label: 'Lumen' }],
    hue: 'sport',
    begins: at(3),
    ends: at(5),
    state: 'soon',
  } as T.EventCard;
  const no = 'A Cellar in Dunmore Heights was changed meanwhile, so it was not deleted.';

  for (const [where, mine, drawn] of [
    ['a program', p, () => menuOf(on, p, p.s).find((i) => i && i.label === 'Stop and delete recording')],
    [
      'a game',
      { s: game.begins, e: game.ends, t: game.title },
      () => gameMenu(game, [game], () => {}).find((i) => i && i.label.startsWith('Stop and delete')),
    ],
  ] as const)
    it(`of ${where} deletes only what it offered to: the server is told which that was, and says no`, async () => {
      const running = booked(mine.t, mine.s, mine.e, { state: 'recording', since: mine.s, stamp: 'running' });
      has(running);
      const button = drawn() as { run: () => void };
      has({ ...running, state: 'done', stamp: 'kept' });
      removed.mockRejectedValue(new ApiError(409, 'changed', no));
      const read = vi.spyOn(data.recordings(), 'expire');
      button.run();
      await settle();
      expect(removed.mock.calls).toEqual([[running.id, 'running']]);
      expect(notices.items.map((n) => n.say)).toEqual([no]);
      expect(read).toHaveBeenCalled();
    });
});

describe('a stretch of a game', () => {
  const game = {
    key: 'e:ramblers-foxes',
    title: 'Ramblers vs Foxes',
    feeds: [{ channel: on.key, source: 'live:1', label: 'Lumen' }],
    hue: 'sport',
    begins: at(3),
    ends: at(5),
    state: 'soon',
  } as T.EventCard;

  it('is a part on its sheet and in its menu, and is canceled by name', async () => {
    const part = last();
    has(part);
    const sheet = show(GameSheet, { open: true, game: { e: game }, among: [game] });
    await settle();
    expect(games.records(game)).toBe(false);
    expect(games.recordState(game)).toBe('part');
    expect(read(sheet)).toContain('“Last fifteen minutes” will record 4:45 to 5:00 AM of this.');
    expect(read(sheet)).not.toContain('Will be recorded');
    const menu = gameMenu(game, [game], () => {}).flatMap((i) => (i ? [i] : []));
    expect(menu.map((i) => i.label).filter((l) => /record|Last/i.test(l))).toEqual([
      'Record',
      'Cancel “Last fifteen minutes”',
    ]);
    menu.find((i) => i.label === 'Cancel “Last fifteen minutes”')!.run!();
    await settle();
    expect(removed.mock.calls).toEqual([[part.id, undefined]]);
    expect(notices.items.map((n) => n.say)).toEqual(['Canceled “Last fifteen minutes”, 4:45 to 5:00 AM.']);
  });

  it('is found by its name on a channel that is none of its feeds, however that is typed', () => {
    has(booked(game.title.toUpperCase(), at(3), at(5), { channel: 'c:other' }));
    expect(games.records(game)).toBe(true);
  });

  it('asked for the game is its own, whatever its hours', () => {
    has(booked('x', at(4), at(5), { event: game.key }));
    expect(games.records(game)).toBe(true);
    expect(games.partsOf(game)).toEqual([]);
  });
});

describe('one that is being recorded', () => {
  /** It runs on past its booked end by its extra minutes. */
  const now = (title: string, start: number, stop: number) =>
    booked(title, start, stop, { state: 'recording', since: start, until: stop + 300 });

  it('says until when, extra minutes included, of a part and by its mark', async () => {
    has(now('Last fifteen minutes', at(4, 30), at(4, 45)));
    const says = '“Last fifteen minutes” is recording 4:30 to 4:50 AM of this.';
    expect(programs().partsSaid(on.key, p)).toEqual([says]);
    expect(programs().runningSaid(on.key, p)).toEqual([]); // the part says it
    expect(labels()).toContain('Stop and delete “Last fifteen minutes”, 4:30 to 4:50 AM');
    has(now(p.t, p.s, p.e)); // the program's own: its name stands above
    expect(programs().recordWords(on.key, p)).toBe('Recording until 5:05 AM');
    expect(programs().runningSaid(on.key, p)).toEqual(['Recording until 5:05 AM.']);
  });

  it('says one sentence of two bookings that would say the same', () => {
    has(now('All night', at(3), at(7)), now('All night', at(3, 30), at(7)));
    expect(programs().runningSaid(on.key, p)).toEqual(['“All night” is recording until 7:05 AM.']);
    has(now('Mornings', at(4, 30), at(4, 45)), now('Mornings', at(4, 30), at(4, 45)));
    expect(programs().partsSaid(on.key, p)).toEqual(['“Mornings” is recording 4:30 to 4:50 AM of this.']);
  });

  it('says it in the reader and the sheet', async () => {
    has({ ...now(p.t, p.s, p.e), ofProgram: true });
    const sheet = show(ProgramSheet, { open: true, of: { on, p } });
    await settle();
    expect(read(sheet)).toContain('Recording until 5:05 AM');
  });

  it('says of one booked over a longer stretch which one records, and until when', () => {
    has(now('All night', at(3), at(7)));
    expect(programs().runningSaid(on.key, p)).toEqual(['“All night” is recording until 7:05 AM.']);
    expect(programs().runningSaid(on.key, undefined)).toEqual(['“All night” is recording until 7:05 AM.']);
  });
});
