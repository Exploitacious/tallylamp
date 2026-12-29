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
  it('keeps the words of the question, and stops whom it named or nobody', async () => {
    const stop = vi.spyOn(later, 'stopLine').mockResolvedValue(undefined);
    house.line = line('h1', 'Stops Kitchen iPad; their place is kept');
    made.push(mount(HouseSheet, { target: document.body, props: { open: true } }));
    await settle();
    button('Stop stream').click();
    await settle();
    house.line = line('h2', 'Stops the living room TV');
    await settle();
    expect(button('Stop stream').textContent).toContain('Stops Kitchen iPad');
    button('Stop stream').click();
    await settle();
    expect(stop).toHaveBeenCalledWith('h1'); // which the server refuses once another has it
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
