// @vitest-environment happy-dom
/**
 * Name and number of a channel are saved when their field is left, so a sheet that closes has to leave the field first. Nothing
 * else does it: Escape and Back move no focus, a phone's browser gives a pressed button none, and only some browsers say anything
 * when a focused field is removed.
 */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest';
import { data } from '../lib/api';
import { later } from '../lib/api/later';
import { router } from '../router';
import ChangeSheet from './ChangeSheet.svelte';

const KEY = 'c:us:beacon';
let close: () => void;
let sent: MockInstance<typeof later.changeChannel>;

async function settle() {
  for (let i = 0; i < 3; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 10));
  }
}

beforeEach(async () => {
  document.body.innerHTML = '<main></main>';
  // Nothing here has a server: what the sheet reads besides the channel stays on its way.
  vi.stubGlobal('fetch', () => new Promise(() => {}));
  data.channel(KEY).put({ card: { key: KEY, kind: 'channel', title: 'Beacon', number: 4 } } as never);
  sent = vi.spyOn(later, 'changeChannel').mockResolvedValue({ count: 1 });
  const stop = router.start(); // what hears the browser's Back
  const sheet = mount(ChangeSheet, { target: document.querySelector('main')!, props: { open: true, of: KEY } });
  close = () => (stop(), void unmount(sheet));
  await settle();
});
afterEach(() => {
  close();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function type(label: string, value: string) {
  const id = [...document.querySelectorAll('label')].find((l) => l.textContent === label)!.htmlFor;
  const field = document.getElementById(id) as HTMLInputElement;
  field.focus();
  field.value = value;
  field.dispatchEvent(new Event('input', { bubbles: true }));
  flushSync();
}
const dialog = () => document.querySelector('dialog')!;

describe('Edit channel', () => {
  for (const [how, shut] of [
    ['Escape', () => dialog().dispatchEvent(new Event('cancel', { cancelable: true }))],
    ['a press outside', () => dialog().click()],
    ['the close button', () => dialog().querySelector<HTMLElement>('button[aria-label="Close"]')!.click()],
    ['Back', () => dispatchEvent(new PopStateEvent('popstate', { state: null }))],
  ] as const)
    it(`saves what was typed when ${how} closes it`, async () => {
      type('Name', 'Kitchen News');
      expect(sent).not.toHaveBeenCalled(); // not at every letter
      shut();
      await settle();
      expect(sent).toHaveBeenCalledExactlyOnceWith(KEY, { name: 'Kitchen News' });
    });
});
