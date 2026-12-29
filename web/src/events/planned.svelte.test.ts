// @vitest-environment happy-dom
/**
 * A mark of a planned recording says what became of it, the same words on a game's tile, its sheet, a channel's schedule and a
 * program's sheet: one that lost its time to another is never promised.
 */
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { data, type EventCard, type Recording } from '../lib/api';
import { later } from '../lib/api/later';
import { games } from '../lib/guide/games.svelte';
import Schedule from '../guide/Schedule.svelte';
import ProgramSheet from '../guide/ProgramSheet.svelte';
import GameSheet from './GameSheet.svelte';
import GameTile from './GameTile.svelte';
import Coming from '../routes/library/Coming.svelte';

const CHANNEL = 'c:us:summit-2';
const at = Math.floor(Date.now() / 1000) + 3600;
const game = (more: Partial<EventCard> = {}) =>
  ({
    key: 'e:ramblers-foxes',
    title: 'Ramblers vs Foxes',
    feeds: [{ channel: CHANNEL, source: 'live:1', label: 'Summit 2' }],
    hue: 'sport',
    begins: at,
    ends: at + 7200,
    state: 'soon',
    ...more,
  }) as EventCard;
const recording = (more: Partial<Recording>) =>
  ({
    id: 7,
    channel: CHANNEL,
    start: at,
    stop: at + 7200,
    state: 'scheduled',
    card: { key: 'r:7', kind: 'recording', title: 'Ramblers vs Foxes' },
    ...more,
  }) as Recording;
const on = { key: CHANNEL, name: 'Summit 2' };
const p = { s: at, e: at + 7200, t: 'Ramblers vs Foxes' };

let shown: ReturnType<typeof mount>[] = [];
function show<P extends Record<string, unknown>>(what: Component<P, object, string>, props: P): HTMLElement {
  const target = document.body.appendChild(document.createElement('div'));
  shown.push(mount(what, { target, props }));
  return target;
}
async function settle() {
  for (let i = 0; i < 3; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 10));
  }
}
beforeEach(() => vi.stubGlobal('fetch', () => new Promise(() => {})));
afterEach(async () => {
  shown.forEach((x) => void unmount(x));
  shown = [];
  await settle();
  document.body.innerHTML = '';
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

/** What a screen reader gets of it, and what stands there to be read. */
const read = (box: Element) => box.textContent!.replace(/\s+/g, ' ');
const WORDS = ['Will be recorded', 'Waiting to record', 'Recording conflict'];
const said = (box: Element) => WORDS.filter((w) => read(box).includes(w));

describe('a planned recording', () => {
  for (const [name, r, words] of [
    ['to come', {}, 'Will be recorded'],
    ['that lost its time', { clash: 'Overlaps Comets at Vipers at 8:30 PM' }, 'Recording conflict'],
    ['that waits', { state: 'waiting' }, 'Waiting to record'],
    ['with nothing coming in yet', { state: 'recording' }, 'Waiting to record'],
  ] as const)
    it(`${name} is marked so wherever it shows`, async () => {
      data.recordings().put([recording(r as Partial<Recording>)]);
      const g = game();
      const places = {
        tile: show(GameTile, { game: { e: g }, onpress: () => {}, items: () => [] }),
        game: show(GameSheet, { open: true, game: { e: g }, among: [g] }),
        schedule: show(Schedule, { on, list: [p], onabout: () => {} }),
        program: show(ProgramSheet, { open: true, of: { on, p } }),
      };
      await settle();
      for (const [where, box] of Object.entries(places)) expect(said(box), where).toEqual([words]);
      // Only a conflict looks like something to decide, and it is not the red of a recording.
      expect(places.tile.querySelector('.record')!.classList.contains('conflict')).toBe(words === 'Recording conflict');
    });

  it('that lost its time is called a conflict in the list of what is to come', async () => {
    const lost = recording({ clash: 'Overlaps Comets at Vipers at 8:30 PM', plan: 'Comets has priority.' });
    const list = show(Coming, { list: [lost] });
    await settle();
    expect(said(list)).toEqual(['Recording conflict']);
  });

  it('of a game with no time is known by the game, wherever it was asked for', async () => {
    const g = game({ key: 'e:herons-otters', title: 'Herons vs Otters', begins: 0, ends: 0 });
    data
      .recordings()
      .put([recording({ id: 9, event: g.key, channel: 'c:elsewhere', card: { ...g, kind: 'recording' } })]);
    const sheet = show(GameSheet, { open: true, game: { e: g }, among: [g] });
    const tile = show(GameTile, { game: { e: g }, onpress: () => {}, items: () => [] });
    await settle();
    expect([said(sheet), said(tile)]).toEqual([['Will be recorded'], ['Will be recorded']]);
    expect(read(sheet)).toContain('Cancel recording');
  });

  it('made here for a game with no time stays marked, and can be cancelled', async () => {
    const g = game({ key: 'e:herons-otters', title: 'Herons vs Otters', begins: 0, ends: 0 });
    const made = recording({
      id: 9,
      event: g.key,
      start: Math.floor(Date.now() / 1000),
      card: { key: 'r:9', kind: 'recording', title: g.title },
    });
    vi.spyOn(later, 'record').mockResolvedValue(made);
    const removed = vi.spyOn(later, 'removeRecording').mockResolvedValue();
    data.recordings().put([]);
    const sheet = show(GameSheet, { open: true, game: { e: g }, among: [g] });
    await games.record(g, true);
    await settle();
    expect(said(sheet)).toEqual(['Will be recorded']);
    expect(read(sheet)).toContain('Cancel recording');

    // What the list says of it since is what the game says.
    data.recordings().put([{ ...made, clash: 'Overlaps Comets at Vipers at 8:30 PM' }]);
    await settle();
    expect(said(sheet)).toEqual(['Recording conflict']);

    await games.record(g, false);
    await settle();
    expect(removed).toHaveBeenCalledWith(9, undefined);
    expect(said(sheet)).toEqual([]);
  });

  it('is marked from what the games came with while the recordings are not here', async () => {
    data.recordings().drop();
    const g = game({ record: true, recordState: 'conflict' });
    const tile = show(GameTile, { game: { e: g }, onpress: () => {}, items: () => [] });
    await settle();
    expect(said(tile)).toEqual(['Recording conflict']);
  });
});
