// @vitest-environment happy-dom
/** The browser writes its time fields by its own language: the sheet says the chosen times by the person's clock. */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_PREFS, session } from '../lib/api';
import { programs } from '../lib/guide/programs.svelte';
import RecordByTime from './RecordByTime.svelte';

let close: () => void;

beforeEach(() => {
  document.body.innerHTML = '<main></main>';
  vi.stubGlobal('fetch', () => new Promise(() => {}));
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date(2026, 0, 2, 18, 2));
});
afterEach(async () => {
  close();
  // A sheet that closes steps back in the browser's history a moment later (router, LAYER_GRACE): not after the page is gone.
  await new Promise((done) => setTimeout(done, 100));
  session.prefs = DEFAULT_PREFS;
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const said = () => document.querySelector('[role="status"]')!.textContent!.trim();
async function type(at: number, value: string) {
  const field = document.querySelectorAll<HTMLInputElement>('input[type="time"]')[at]!;
  field.value = value;
  field.dispatchEvent(new Event('input', { bubbles: true }));
  flushSync();
  await tick();
}

describe('Schedule a recording', () => {
  it('calls one that nobody names after its channel, without an hour', async () => {
    const record = vi.spyOn(programs(), 'record').mockResolvedValue(true);
    const sheet = mount(RecordByTime, {
      target: document.querySelector('main')!,
      props: { open: true, on: { key: 'c:us:beacon', name: 'Beacon' } },
    });
    close = () => void unmount(sheet);
    flushSync();
    await tick();
    document.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    expect(record.mock.lastCall![1]).toMatchObject({ t: 'Beacon' });
  });

  for (const [clock24, hour, earlier] of [
    [false, '6:30 PM to 7:30 PM', '4:00 PM to 5:00 PM'],
    [true, '18:30 to 19:30', '16:00 to 17:00'],
  ] as const)
    it(`says from when to when by a ${clock24 ? '24' : '12'}-hour clock`, async () => {
      session.prefs = { ...DEFAULT_PREFS, clock24 };
      const sheet = mount(RecordByTime, {
        target: document.querySelector('main')!,
        props: { open: true, on: { key: 'c:us:beacon', name: 'Beacon' } },
      });
      close = () => void unmount(sheet);
      flushSync();
      await tick();
      expect(said()).toBe(`${hour}, 1 hour.`);
      await type(0, '16:00');
      await type(1, '17:00');
      expect(said()).toBe(`${earlier}. That time has already passed.`);
      await type(1, '');
      expect(said()).toBe('Enter a start time and an end time.');
    });
});
