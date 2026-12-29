// @vitest-environment happy-dom
/**
 * Name and number of a channel are saved when their field is left, so a sheet that closes has to leave the field first. Nothing
 * else does it: Escape and Back move no focus, a phone's browser gives a pressed button none, and only some browsers say anything
 * when a focused field is removed.
 */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest';
import { ApiError, data } from '../lib/api';
import { later } from '../lib/api/later';
import { router } from '../router';
import ChangeSheet from './ChangeSheet.svelte';

const KEY = 'c:us:beacon';
let close: () => Promise<void>;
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
  // The router listens on until what the sheet still does is done: it takes its step out of the history, and hears of it.
  close = async () => {
    void unmount(sheet);
    // A sheet that was closing gives the focus back a moment later. happy-dom lets that be the body, which a browser doesn't:
    // the next test's field would lose the focus to it.
    await new Promise((done) => setTimeout(done, 300));
    stop();
  };
  await settle();
});
afterEach(async () => {
  await close();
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

describe('Edit channel, closed before the card has been read again', () => {
  for (const [label, value, want] of [
    ['Name', 'Kitchen News', { name: 'Kitchen News' }],
    ['Number', '12', { number: 12 }],
  ] as const)
    it(`does not send the old ${label.toLowerCase()} back over the new one`, async () => {
      type(label, value);
      (document.activeElement as HTMLElement).blur(); // saved, and here nobody ever answers what the card says now
      await settle();
      expect(sent).toHaveBeenCalledExactlyOnceWith(KEY, want);
      [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === 'Done')!.click();
      await settle();
      expect(sent).toHaveBeenCalledOnce();
    });
});

describe('Edit channel, when the server does not take the name', () => {
  const field = () => document.querySelector<HTMLInputElement>('input')!;
  const button = (name: string) => [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === name);
  const esc = () => dialog().dispatchEvent(new Event('cancel', { cancelable: true }));

  /** Each write waits here for its answer. */
  let answers: ((taken: boolean) => void)[];
  beforeEach(() => {
    answers = [];
    sent.mockImplementation(
      () =>
        new Promise((resolve, reject) =>
          answers.push((taken) => (taken ? resolve({ count: 1 }) : reject(new ApiError(409, 'no', 'Not that name.')))),
        ),
    );
  });

  for (const [how, shut] of [
    ['Done', () => button('Done')!.click()],
    ['Escape', esc],
    ['the close button', () => dialog().querySelector<HTMLElement>('button[aria-label="Close"]')!.click()],
  ] as const)
    it(`waits for the answer to ${how}, and keeps the sheet, the text and the cursor when it is no`, async () => {
      type('Name', 'Kitchen News');
      shut();
      await settle();
      expect(dialog(), 'closed with the save still on its way').not.toBeNull();
      expect(sent).toHaveBeenCalledOnce();
      answers[0]!(false);
      await settle();
      expect(dialog().open).toBe(true);
      expect(field().value).toBe('Kitchen News');
      expect(document.activeElement).toBe(field());
      // Again: it is sent again, and closes once the server has it.
      shut();
      await settle();
      expect(sent).toHaveBeenCalledTimes(2);
      answers[1]!(true);
      await settle();
      await new Promise((done) => setTimeout(done, 300));
      expect(document.querySelector('dialog')).toBeNull();
    });

  it('can be left without saving', async () => {
    type('Name', 'Kitchen News');
    button('Done')!.click();
    await settle();
    answers[0]!(false);
    await settle();
    // As a person does it: the focus goes to the button first, which must not save the field once more.
    expect(document.activeElement).toBe(field());
    button('Discard changes')!.focus();
    button('Discard changes')!.click();
    await settle();
    await new Promise((done) => setTimeout(done, 300));
    expect(document.querySelector('dialog')).toBeNull();
    expect(sent).toHaveBeenCalledOnce();
  });
});
