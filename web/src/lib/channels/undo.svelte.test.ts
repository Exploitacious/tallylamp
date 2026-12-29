// @vitest-environment happy-dom
/**
 * The Undo of a change to channels goes once somebody has been at them again, here or on another device: what it would give
 * back is not what its sentence says any more.
 */
import { flushSync, tick } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resync, clearCache } from '../api/cache.svelte';
import { events } from '../api/events.svelte';
import { later } from '../api/later';
import { notices } from '../api/stores.svelte';
import type * as T from '../api/types';
import { restore } from './edit';

let edits: T.EditedChannel[];
const edited = (shift: number) =>
  ({
    card: { key: 'c:a', kind: 'channel', title: 'Lumen' },
    edit: { shift },
    was: { name: 'Lumen' },
  }) as T.EditedChannel;

async function settle() {
  for (let i = 0; i < 4; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 0));
  }
}
const said = () => notices.items.map((n) => [n.say, n.action?.label]);
const restored = [['Restored the defaults of Lumen.', 'Undo']];

beforeEach(async () => {
  vi.stubGlobal('fetch', () => new Promise(() => undefined));
  edits = [];
  vi.spyOn(later, 'channelEdits').mockImplementation(async () => ({ channels: edits }));
  vi.spyOn(later, 'restoreChannel').mockResolvedValue({ count: 1, undo: 'once' });
  await restore('c:a', 'Lumen', 'Restored the defaults of Lumen.');
  await settle();
});
afterEach(() => {
  notices.items = [];
  clearCache();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('the Undo of a change to channels', () => {
  it('stands while the edits read as they did, and goes when the channel is changed again', async () => {
    resync(); // the echo of the press itself, or a change to something else
    await settle();
    expect(said()).toEqual(restored);
    edits = [edited(30)];
    resync();
    await settle();
    expect(said()).toEqual([]);
  });
  it('goes when another device changes what is hidden, a favorite or on a list', async () => {
    for (const what of ['hidden', 'favorites', 'lists']) {
      await restore('c:a', 'Lumen', 'Restored the defaults of Lumen.');
      await settle();
      expect(said()).toEqual(restored);
      events.tell('changed', { what });
      await settle();
      expect(said()).toEqual([]);
    }
  });
});
