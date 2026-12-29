// @vitest-environment happy-dom
/** The menus over many channels change as many as their title says, or close. */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { clearCache, invalidate } from '../../../lib/api/cache.svelte';
import { api } from '../../../lib/api/client';
import { later } from '../../../lib/api/later';
import { notices } from '../../../lib/api/stores.svelte';
import { ApiError } from '../../../lib/api/client';
import type * as T from '../../../lib/api/types';
import { menu } from '../../../lib/ui';
import MenuHost from '../../../lib/ui/MenuHost.svelte';
import Many from './Many.svelte';

async function settle() {
  for (let i = 0; i < 4; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 0));
  }
  flushSync();
}
const made: object[] = [];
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

describe('a menu over all channels of a list', () => {
  it('offers Undo of what it changed, by the name the change gave itself', async () => {
    vi.stubGlobal('fetch', () => new Promise(() => undefined));
    vi.spyOn(api, 'guide').mockImplementation(
      async () => ({ total: 2, channels: [], rows: [] }) as unknown as T.GuideWindow,
    );
    vi.spyOn(later, 'changeChannels').mockResolvedValue({ count: 2, undo: 'once' });
    const back = vi.spyOn(later, 'undoChannels').mockResolvedValue({ count: 2 });
    made.push(mount(MenuHost, { target: document.body }), mount(Many, { target: document.body }));
    await settle();
    [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === 'Select all 2')!.click();
    await settle();
    [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === 'More')!.click();
    await settle();
    menu.choose(menu.now!.items.find((i) => i?.label === 'Move listings 1 hour later')!);
    await settle();
    expect(notices.items.map((n) => [n.say, n.action?.label])).toEqual([['Moved the listings of 2 channels.', 'Undo']]);
    notices.items[0]!.action!.run();
    await settle();
    expect(back).toHaveBeenCalledWith('once');
  });

  for (const [button, title, then, how] of [
    ['More', '2 channels', 3, 'another number'],
    ['Add to', 'Add to', 3, 'another number'],
    ['More', '2 channels', 2, 'as many others'],
    ['Add to', 'Add to', 2, 'as many others'],
  ] as const)
    it(`${button}: closes and says so once the list holds ${how}`, async () => {
      let total = 2;
      vi.stubGlobal('fetch', () => new Promise(() => undefined));
      vi.spyOn(api, 'guide').mockImplementation(
        async () => ({ total, channels: [], rows: [] }) as unknown as T.GuideWindow,
      );
      made.push(mount(MenuHost, { target: document.body }), mount(Many, { target: document.body }));
      await settle();
      const press = async (words: string) => {
        [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === words)!.click();
        await settle();
      };
      await press('Select all 2');
      await press(button);
      expect(menu.now?.title).toBe(title);
      total = then;
      await invalidate('guide');
      await settle();
      expect(menu.now).toBeNull();
      expect(notices.items.map((n) => n.say)).toEqual(['The list of channels was changed meanwhile.']);
    });
});

it('says once that the channels could not be read', async () => {
  vi.stubGlobal('fetch', () => new Promise(() => undefined));
  vi.spyOn(api, 'guide').mockRejectedValue(new ApiError(503, 'starting', 'The server is starting.'));
  made.push(mount(Many, { target: document.body }));
  await settle();
  expect(notices.items.map((n) => n.say)).toEqual(['The server is starting.']);
});
