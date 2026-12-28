// @vitest-environment happy-dom
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import ChangeSheet from '../../channel/ChangeSheet.svelte';
import Variants from '../../channel/Variants.svelte';
import Watchlist from '../../routes/library/Watchlist.svelte';
import HouseLine from '../../routes/titles/HouseLine.svelte';
import { clearCache } from './cache.svelte';
import { api } from './client';
import { later } from './later';
import { marks } from './stores.svelte';
import { forget } from './turns';
import type * as T from './types';

/**
 * What a part of a page keeps of its own after a press gives way once the server has answered: what another device did
 * to the same thing since then is what it shows.
 */

let close: () => void = () => undefined;
afterEach(() => {
  close();
  close = () => undefined;
  document.body.innerHTML = '';
  marks.clear();
  clearCache();
  vi.restoreAllMocks();
});
async function settle() {
  for (let i = 0; i < 4; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 0));
  }
  flushSync();
}
const button = (words: string) =>
  [...document.querySelectorAll('button')].find(
    (b) => b.textContent!.includes(words) || b.getAttribute('aria-label')?.includes(words),
  );

describe('the feed that comes first', () => {
  it('is what the channel says once it was read again', async () => {
    const feed = (source: string, rank: number) => ({ source, rank, rawName: source, label: '', claimed: {} });
    const c = {
      card: { key: 'c:a', kind: 'channel', title: 'Lumen' },
      channel: { variants: [feed('live:1', 0), feed('live:2', 1)] },
    } as unknown as T.ChannelDetail;
    vi.spyOn(later, 'setFirst').mockResolvedValue(undefined);
    const made = mount(Variants, { target: document.body, props: { c, onplay: () => undefined } });
    close = () => void unmount(made);
    flushSync();
    const automatic = () => document.querySelector('.auto')!.getAttribute('aria-checked');
    button('live:2')!.click();
    flushSync();
    expect(automatic(), 'shown at once').toBe('false');
    // Another device chose "Automatic" again before the channel was read: it says what it said before.
    await settle();
    expect(automatic()).toBe('true');
  });
});

describe('saving a film to the server', () => {
  it('is over once another device has stopped it', async () => {
    vi.spyOn(later, 'fetchTitle').mockResolvedValue({ fetching: true, have: 1, total: 10, eta: '' } as never);
    const made = mount(HouseLine, {
      target: document.body,
      props: { key: 'm:a', title: 'm:a', name: 'Save to server', here: false, status: null },
    });
    close = () => void unmount(made);
    flushSync();
    button('Save to server')!.click();
    // Read again, the page says that nothing is coming in.
    await settle();
    expect(button('Save to server'), 'the page still says it is being saved').toBeTruthy();
    expect(button('Stop saving')).toBeFalsy();
  });
});

describe('a program taken off the watchlist', () => {
  it('is on it again once another device has put it back', async () => {
    const program = {
      key: 'c:a@100',
      channel: 'c:a',
      start: 100,
      stop: 200,
      state: 'coming',
      card: { key: 'c:a', kind: 'program', title: 'Mirror', sub: 'Lumen' },
    } as unknown as T.SavedProgram;
    vi.spyOn(later, 'removeProgram').mockResolvedValue({ undo: 'off' });
    vi.spyOn(api, 'library').mockResolvedValue({ programs: [program], watchlist: [] } as unknown as T.Library);
    const made = mount(Watchlist, { target: document.body, props: { cards: [], programs: [program] } });
    close = () => void unmount(made);
    flushSync();
    button('Remove Mirror')!.click();
    flushSync();
    expect(button('Remove Mirror'), 'gone at once').toBeFalsy();
    await settle();
    // The phone saves it again: the list is the same as before the press, and this device is told of the change.
    forget('watchlist', 'c:a@100');
    await settle();
    expect(button('Remove Mirror')).toBeTruthy();
  });
});

describe('a name typed again after another device changed it back', () => {
  it('is sent', async () => {
    // The other device restores the name at once: every reading says what it said before the press.
    vi.spyOn(api, 'channel').mockImplementation(
      async () =>
        ({
          card: { key: 'c:a', kind: 'channel', title: 'Lumen', number: 5 },
          channel: { variants: [] },
        }) as unknown as T.ChannelDetail,
    );
    vi.spyOn(later, 'groups').mockResolvedValue({ groups: [] } as unknown as T.Groups);
    const change = vi.spyOn(later, 'changeChannel').mockResolvedValue({} as T.ChannelsChanged);
    const made = mount(ChangeSheet, { target: document.body, props: { open: true, of: 'c:a' } });
    close = () => void unmount(made);
    await settle();
    const rename = async (to: string) => {
      const field = document.querySelector<HTMLInputElement>('.fields input')!;
      field.value = to;
      field.dispatchEvent(new Event('input', { bubbles: true }));
      flushSync();
      field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      await settle();
    };
    await rename('Lumen Plus');
    await rename('Lumen Plus');
    expect(change).toHaveBeenCalledTimes(2);
  });
});
