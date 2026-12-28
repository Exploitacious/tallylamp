// @vitest-environment happy-dom
/** Settings pages: hours by the person's clock, a choice beside its name, and a Save that has something to save. */
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, data, DEFAULT_PREFS, session, type Boot, type House, type Services } from '../../lib/api';
import { later } from '../../lib/api/later';
import Bring from './channels/Bring.svelte';
import { settingsShut } from '../../lib/pin/shut';
import Online from './Online.svelte';
import Programs from './Programs.svelte';
import Storage from './Storage.svelte';
import TraktAccount from './TraktAccount.svelte';

let close: () => void;

async function settle() {
  for (let i = 0; i < 3; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 10));
  }
}
async function open(page: Component) {
  const up = mount(page, { target: document.querySelector('main')! });
  close = () => void unmount(up);
  await settle();
}
const said = () => document.querySelector('main')!.textContent!.replace(/\s+/g, ' ');
const button = (name: string) =>
  [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === name) as HTMLButtonElement;

beforeEach(() => {
  document.body.innerHTML = '<main></main>';
  vi.stubGlobal('fetch', () => new Promise(() => {}));
});
afterEach(() => {
  close();
  session.prefs = DEFAULT_PREFS;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('the lock before the household settings', () => {
  it('is shut again the moment the time of the PIN is up, for the pages and for the search', () => {
    close = () => (session.boot = undefined);
    const now = Math.floor(Date.now() / 1000);
    const locks = (l: object) => (session.boot = { locks: { settings: true, ...l } } as unknown as Boot);
    locks({});
    expect(settingsShut()).toBe(true);
    locks({ door: true });
    expect(settingsShut()).toBe(false);
    locks({ door: true, doorUntil: now + 60 });
    expect(settingsShut()).toBe(false);
    // The server is asked again a second later; until then it still says that the door is open.
    locks({ door: true, doorUntil: now - 1 });
    expect(settingsShut()).toBe(true);
  });
});

describe('Storage and recording', () => {
  const house = {
    reelGb: 40,
    reelHours: 3,
    filmGb: 200,
    fetchWhen: 'hours',
    fetchFrom: 2,
    fetchTo: 6,
    awayKbps: 5000,
    disk: { freeBytes: 4e11, reelBytes: 1e10, filmBytes: 6e10, keepBytes: 2e10 },
    source: { hasTv: false },
  } as unknown as House;
  for (const [clock24, from, to, late] of [
    [false, '2 AM', '6 AM', 'from 10 PM to before 5 AM'],
    [true, '02:00', '06:00', 'from 22:00 to before 05:00'],
  ] as const)
    it(`writes its hours as a ${clock24 ? '24' : '12'}-hour clock does`, async () => {
      session.prefs = { ...DEFAULT_PREFS, clock24 };
      data.house().put(house);
      await open(Storage);
      expect(said()).toContain(`Start time By your server's clock. ${from}`);
      expect(said()).toContain(`End time ${to}`);
      expect(said()).toContain(late);
    });
});

describe('Import', () => {
  it('puts the choice beside the name, without saying the name twice', async () => {
    vi.spyOn(later, 'matchBrought').mockResolvedValue({
      format: 'names',
      groups: [],
      lists: [{ for: 'favorites', rows: [{ said: 'Beacon', how: 'unsure', cards: [] }] }],
    });
    await open(Bring);
    const box = document.querySelector('textarea')!;
    box.value = 'Beacon';
    box.dispatchEvent(new Event('input', { bubbles: true }));
    flushSync();
    button('Find matches').click();
    await settle();
    const row = [...document.querySelectorAll('li')].find((li) => li.textContent!.includes('Beacon'))!;
    expect(row.querySelector('.setting')).toBeNull();
    // Still what the button is called.
    const names = row.querySelector('button')!.getAttribute('aria-labelledby')!.split(' ');
    expect(names.map((id) => document.getElementById(id)!.textContent!.trim()).join(' ')).toBe(
      'Match “Beacon” to a channel Choose',
    );
    expect(row.querySelector('button')!.textContent!.trim()).toBe('Choose');
  });
});

describe('Online services', () => {
  it('offers to save Trakt only when there is something to save', async () => {
    vi.spyOn(later, 'services').mockResolvedValue({
      subtitles: { on: false },
      trakt: { on: true, clientId: 'abc', hasSecret: true, people: [] },
    } as Services);
    await open(Online);
    expect(button('Save').disabled).toBe(true);
    const type = (label: string, value: string) => {
      const of = [...document.querySelectorAll('label')].find((l) => l.textContent === label)!.htmlFor;
      const field = document.getElementById(of) as HTMLInputElement;
      field.value = value;
      field.dispatchEvent(new Event('input', { bubbles: true }));
      flushSync();
    };
    type('Client secret', 'new');
    expect(button('Save').disabled).toBe(false);
    type('Client secret', '');
    type('Client ID', 'abcd');
    expect(button('Save').disabled).toBe(false);
  });
});

describe('a page that could not be read', () => {
  const down = () => new ApiError(502, 'bad_gateway', 'The server is starting.');
  it.each([
    ['API access', Programs, 'tokens', [], 'No API keys yet.'],
    ['Trakt', TraktAccount, 'trakt', { available: false }, "Trakt isn't set up yet."],
    ['Online services', Online, 'services', { subtitles: {}, trakt: {} }, 'Not set up yet.'],
  ] as [string, Component, 'tokens' | 'trakt' | 'services', object, string][])(
    'says why, and %s is there after another try',
    async (_name, page, read, answer, there) => {
      const ask = vi.spyOn(later, read).mockRejectedValueOnce(down());
      ask.mockResolvedValue(answer as never);
      await open(page);
      expect(said()).toContain('The server is starting.');
      expect(said()).not.toContain(there);
      button('Try again').click();
      await settle();
      expect(said()).toContain(there);
      expect(said()).not.toContain('The server is starting.');
    },
  );
});
