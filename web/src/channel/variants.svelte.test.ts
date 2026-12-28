// @vitest-environment happy-dom
/** Which feed is tried first, pressed twice before the server has answered. */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterAll, afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, notices, type ChannelDetail } from '../lib/api';
import { clearCache } from '../lib/api/cache.svelte';
import { api } from '../lib/api/client';
import { later } from '../lib/api/later';
import { data } from '../lib/api/resources';
import { menu } from '../lib/ui';
import Variants from './Variants.svelte';

let close: () => void = () => undefined;
afterEach(() => {
  close();
  menu.close();
  notices.items = [];
  clearCache();
  document.body.innerHTML = '';
  vi.restoreAllMocks();
});
// A closed menu gives up its history entry a moment later: not after the test's page is gone.
afterAll(() => new Promise((done) => setTimeout(done, 100)));
async function settle() {
  flushSync();
  await tick();
  await new Promise((done) => setTimeout(done, 0));
  flushSync();
}

describe('the preferred feed', () => {
  it('is what the server has when two presses are both refused', async () => {
    const refusals: (() => void)[] = [];
    vi.spyOn(later, 'setFirst').mockImplementation(
      () => new Promise((_, no) => refusals.push(() => no(new ApiError(409, 'no', 'Not saved.')))),
    );
    const c = {
      card: { key: 'c:a', title: 'Lumen' },
      channel: {
        variants: [
          { source: '1', rank: 0, rawName: 'One', claimed: {} },
          { source: '2', rank: 1, rawName: 'Two', claimed: {} },
        ],
      },
    } as unknown as ChannelDetail;
    const made = mount(Variants, { target: document.body, props: { c, onplay: () => undefined } });
    close = () => void unmount(made);
    const radios = [...document.querySelectorAll<HTMLButtonElement>('[role=radio]')];
    radios[1]!.click();
    flushSync();
    radios[2]!.click();
    flushSync();
    for (const refuse of refusals) {
      refuse();
      await settle();
    }
    expect(radios.map((r) => r.getAttribute('aria-checked'))).toEqual(['true', 'false', 'false']);
  });
});

describe('a feed that was split off', () => {
  it('loses its Undo once somebody else has joined it again', async () => {
    const detail = (...sources: string[]) =>
      ({
        card: { key: 'c:a', title: 'Lumen' },
        channel: { variants: sources.map((source, rank) => ({ source, rank, rawName: source, claimed: {} })) },
      }) as unknown as ChannelDetail;
    let server = detail('1', '2');
    vi.spyOn(api, 'channel').mockImplementation(async () => structuredClone(server));
    vi.spyOn(later, 'regroup').mockImplementation(async () => void (server = detail('1')));
    const made = mount(Variants, { target: document.body, props: { c: server, onplay: () => undefined } });
    close = () => void unmount(made);
    document.querySelectorAll<HTMLButtonElement>('[aria-label^="More for"]')[1]!.click();
    await settle();
    menu.now!.items.find((i) => i && i.label === 'Split into a separate channel')!.run!();
    menu.close();
    await settle();
    await data.channel('c:a').refresh();
    await settle();
    expect(notices.items.map((n) => n.say)).toEqual(['2 is now a separate channel.']);
    data.channel('c:a').put(detail('1', '2'));
    await settle();
    expect(notices.items).toEqual([]);
  });
});
