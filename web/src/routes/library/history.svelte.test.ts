// @vitest-environment happy-dom
/**
 * History keeps the older pages it was asked for. When the history changes, here or on another device, they are read again: an
 * entry that was removed leaves them, a channel has its new name, and a cleared history shows none of them.
 */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { invalidate } from '../../lib/api';
import { later } from '../../lib/api/later';
import History from './History.svelte';

const now = Math.floor(Date.now() / 1000);
const entry = (id: number, title: string) => ({
  id,
  at: now - id * 600,
  secs: 300,
  card: { key: `c:us:${id}`, kind: 'channel', title },
});
/** What the server has, newest first, two to a page. */
let kept: ReturnType<typeof entry>[];
let page: ReturnType<typeof mount>;

async function settle() {
  for (let i = 0; i < 4; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 10));
  }
}
const titles = () => [...document.querySelectorAll('.days [data-item] .title')].map((e) => e.textContent!.trim());

beforeEach(async () => {
  kept = ['Beacon', 'Copper', 'Harbor', 'Lantern', 'Meridian'].map((t, i) => entry(i + 1, t));
  vi.spyOn(later, 'history').mockImplementation(async (before) => {
    const left = kept.filter((h) => before === undefined || h.at < before);
    return { items: left.slice(0, 2), more: left.length > 2 } as never;
  });
  // The week is told from all of it: that reading is not what is looked at here.
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      observe() {}
      disconnect() {}
    },
  );
  vi.stubGlobal('fetch', () => new Promise(() => {}));
  document.body.innerHTML = '<main></main>';
  page = mount(History, { target: document.querySelector('main')! });
  await settle();
});
afterEach(() => {
  void unmount(page);
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('History, older pages', () => {
  it('are read again when the history changes, as far back as they went', async () => {
    expect(titles()).toEqual(['Beacon', 'Copper', 'Harbor', 'Lantern', 'Meridian']);
    kept = kept.filter((h) => h.card.title !== 'Lantern');
    kept[2] = entry(3, 'Harbor Lights');
    invalidate('history');
    await settle();
    expect(titles()).toEqual(['Beacon', 'Copper', 'Harbor Lights', 'Meridian']);
  });

  it('are gone with a history that was cleared elsewhere', async () => {
    kept = [];
    invalidate('history');
    await settle();
    expect(titles()).toEqual([]);
  });
});
