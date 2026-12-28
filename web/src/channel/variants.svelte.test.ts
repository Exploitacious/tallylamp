// @vitest-environment happy-dom
/** Which feed is tried first, pressed twice before the server has answered. */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, type ChannelDetail } from '../lib/api';
import { later } from '../lib/api/later';
import Variants from './Variants.svelte';

let close: () => void = () => undefined;
afterEach(() => {
  close();
  document.body.innerHTML = '';
  vi.restoreAllMocks();
});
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
