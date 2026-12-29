// @vitest-environment happy-dom
/** The form's own words about the hours follow the person's clock. */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_PREFS, session } from '../lib/api';
import SeriesSheet from './SeriesSheet.svelte';

let close: () => void;

beforeEach(() => {
  document.body.innerHTML = '<main></main>';
  vi.stubGlobal('fetch', () => new Promise(() => {}));
});
afterEach(async () => {
  close();
  // A sheet that closes steps back in the browser's history a moment later (router, LAYER_GRACE): not after the page is gone.
  await new Promise((done) => setTimeout(done, 100));
  session.prefs = DEFAULT_PREFS;
  vi.unstubAllGlobals();
});

describe('Schedule a recording', () => {
  for (const [clock24, five] of [
    [false, '5 AM'],
    [true, '05:00'],
  ] as const)
    it(`says where a day ends by a ${clock24 ? '24' : '12'}-hour clock`, async () => {
      session.prefs = { ...DEFAULT_PREFS, clock24 };
      const sheet = mount(SeriesSheet, {
        target: document.querySelector('main')!,
        props: {
          seed: {
            clock: true,
            start: new Date(2026, 0, 2, 2, 0).getTime() / 1000,
            channel: { key: 'c:us:beacon', title: 'Beacon' },
          },
          onclose: () => undefined,
        },
      });
      close = () => void unmount(sheet);
      flushSync();
      await tick();
      expect(document.body.textContent).toContain(`Times before ${five} count toward the previous day.`);
    });
});

describe('The time in the field', () => {
  // The browser writes its field by its own language, so the sheet has to say the time by the person's clock.
  for (const [clock24, chosen] of [
    [false, '6:15 PM'],
    [true, '18:15'],
  ] as const)
    for (const clock of [true, false])
      it(`is said by a ${clock24 ? '24' : '12'}-hour clock ${clock ? 'by day and time' : 'for a series'}`, async () => {
        session.prefs = { ...DEFAULT_PREFS, clock24 };
        const sheet = mount(SeriesSheet, {
          target: document.querySelector('main')!,
          props: {
            seed: {
              clock,
              title: 'Harbor News',
              start: new Date(2026, 0, 2, 18, 15).getTime() / 1000,
              channel: { key: 'c:us:beacon', title: 'Beacon' },
            },
            onclose: () => undefined,
          },
        });
        close = () => void unmount(sheet);
        flushSync();
        await tick();
        expect(document.body.textContent).toContain(
          clock ? `Starts at ${chosen}.` : `Includes airings up to 1 hour before or 90 minutes after ${chosen}.`,
        );
      });
});
