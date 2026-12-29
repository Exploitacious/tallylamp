// @vitest-environment happy-dom
/** "Activity": the question before a stream is stopped, and a device's menu, are about what played when they opened. */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearCache } from '../lib/api/cache.svelte';
import { later } from '../lib/api/later';
import { house, notices } from '../lib/api/stores.svelte';
import type * as T from '../lib/api/types';
import { menu } from '../lib/ui';
import MenuHost from '../lib/ui/MenuHost.svelte';
import { player } from '../lib/player';
import ConflictSheet from './ConflictSheet.svelte';
import HouseSheet from './HouseSheet.svelte';

async function settle() {
  for (let i = 0; i < 3; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 0));
  }
  flushSync();
}
const made: object[] = [];
const card = { key: 'c:a', kind: 'channel', title: 'Lumen' } as T.Card;
const line = (holder: string, stops: string): T.Line => ({
  state: 'busy',
  say: 'Kitchen iPad is watching Lumen.',
  card,
  canStop: true,
  holder,
  stops,
});
const button = (words: string) =>
  [...document.querySelectorAll('button')].find((b) => b.textContent!.trim().startsWith(words))!;

beforeEach(() => {
  vi.stubGlobal('fetch', () => new Promise(() => undefined));
  made.push(mount(MenuHost, { target: document.body }));
});
afterEach(async () => {
  menu.close();
  await Promise.all(made.splice(0).map((m) => unmount(m)));
  // A closed menu steps back in the browser's history a moment later (router): not under the next test's menu.
  await new Promise((done) => setTimeout(done, 100));
  await settle();
  document.body.innerHTML = '';
  notices.items = [];
  clearCache();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('"Stop stream", asked and then answered', () => {
  const ask = async () => {
    const stop = vi.spyOn(later, 'stopLine').mockResolvedValue(undefined);
    house.line = line('h1', 'Stops Kitchen iPad; their place is kept');
    made.push(mount(HouseSheet, { target: document.body, props: { open: true } }));
    await settle();
    button('Stop stream').click();
    await settle();
    return stop;
  };

  it('stops the holder it was asked about while the holder and the words stay', async () => {
    const stop = await ask();
    house.line = { ...line('h1', 'Stops Kitchen iPad; their place is kept'), say: 'Kitchen iPad is paused.' };
    await settle();
    button('Stop stream').click();
    await settle();
    expect(stop).toHaveBeenCalledWith('h1');
  });

  it('closes and says so once that device is on something else, also in the same words', async () => {
    const stop = await ask();
    house.line = line('h2', 'Stops Kitchen iPad; their place is kept');
    await settle();
    expect(button('Cancel')).toBeUndefined();
    expect(notices.items.map((n) => n.say)).toEqual(['What would be stopped has changed.']);
    expect(stop).not.toHaveBeenCalled();
  });

  it('closes and says so once it would stop more than it named', async () => {
    const stop = await ask();
    house.line = line('h1', 'Stops Kitchen iPad; their place is kept. Also stops recording The final');
    await settle();
    expect(button('Cancel')).toBeUndefined();
    expect(notices.items.map((n) => n.say)).toEqual(['What would be stopped has changed.']);
    expect(stop).not.toHaveBeenCalled();
    button('Stop stream').click(); // the question again, in the words of now
    await settle();
    expect(button('Stop stream').textContent).toContain('Also stops recording The final');
  });
});

describe('the question of who gets the connection', () => {
  it('is asked again once it would stop more than it named', async () => {
    const play = vi.spyOn(player, 'play').mockResolvedValue(undefined);
    const holder = line('h1', 'Stops Kitchen iPad; their place is kept');
    house.line = holder;
    player.target = { key: 'c:b' };
    player.conflict = { id: 'q', title: 'Kitchen iPad is watching Lumen.', body: '', holder, options: [] };
    made.push(mount(ConflictSheet, { target: document.body }));
    await settle();
    house.line = { ...holder, say: 'Kitchen iPad is paused.' };
    await settle();
    expect(play).not.toHaveBeenCalled();
    house.line = line('h1', 'Stops Kitchen iPad and Den TV; their places are kept');
    await settle();
    expect(play).toHaveBeenCalledOnce();
    player.conflict = player.target = undefined;
  });
});

describe('the menu of a device that plays', () => {
  it('closes and says so once it plays something else', async () => {
    const screen = (key: string) => [{ id: 's2', name: 'Den TV', kind: 'tv', online: true, playing: { ...card, key } }];
    house.screens = screen('c:a') as T.Screen[];
    made.push(mount(HouseSheet, { target: document.body, props: { open: true } }));
    await settle();
    document.querySelector<HTMLButtonElement>('[aria-label*="Den TV"]')!.click();
    await settle();
    expect(menu.now?.items.map((i) => i?.label)).toEqual(['Play or pause', 'Stop']);
    house.screens = screen('c:b') as T.Screen[];
    await settle();
    expect(menu.now).toBeNull();
    expect(notices.items.map((n) => n.say)).toEqual(['What plays on Den TV has changed.']);
  });
});

describe("this device's own video", () => {
  it('can be gone back to and stopped also while nothing is streaming', async () => {
    const stop = vi.spyOn(player, 'stop').mockResolvedValue(undefined);
    house.line = { state: 'free', say: '' };
    Object.assign(player, { status: 'paused', card: { key: 'm:a', kind: 'film', title: 'Dune' }, atPlayer: false });
    made.push(mount(HouseSheet, { target: document.body, props: { open: true } }));
    await settle();
    expect(document.body.textContent).toContain('On this device');
    expect(button('Return to player')).toBeDefined();
    button('Stop').click();
    expect(stop).toHaveBeenCalled();
    Object.assign(player, { status: 'idle', card: undefined });
  });

  it('is said once when the connection is on it, with a way to stop also for a child', async () => {
    house.line = { ...line('h1', ''), mine: true, canStop: false };
    Object.assign(player, { status: 'playing', card, atPlayer: false });
    made.push(mount(HouseSheet, { target: document.body, props: { open: true } }));
    await settle();
    expect(document.body.textContent).not.toContain('On this device');
    expect([button('Return to player'), button('Stop')].map(Boolean)).toEqual([true, true]);
    Object.assign(player, { status: 'idle', card: undefined });
  });
});
