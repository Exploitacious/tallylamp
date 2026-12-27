// @vitest-environment happy-dom
/** What the sheets about the provider connection say: looked at before it is said, and by the person's own clock. */
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { data, DEFAULT_PREFS, house, session } from '../lib/api';
import { clock } from '../lib/clock.svelte';
import { player } from '../lib/player';
import { stage } from '../watch/stage.svelte';
import Quality from '../watch/Quality.svelte';
import Screens from '../watch/Screens.svelte';
import ConflictSheet from './ConflictSheet.svelte';
import HouseSheet from './HouseSheet.svelte';
import NameDevice from './NameDevice.svelte';

let close: () => void;

async function open(sheet: Component<never>, props: object = {}) {
  const up = mount(sheet as Component<object>, { target: document.querySelector('main')!, props });
  close = () => void unmount(up);
  for (let i = 0; i < 3; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 10));
  }
}
const said = () => document.body.textContent!.replace(/\s+/g, ' ');

beforeEach(() => {
  document.body.innerHTML = '<main></main>';
  vi.stubGlobal('fetch', () => new Promise(() => {}));
});
afterEach(async () => {
  close();
  // A sheet that closes steps back in the browser's history a moment later (router, LAYER_GRACE): not after the page is gone.
  await new Promise((done) => setTimeout(done, 100));
  stage.panel = '';
  session.prefs = DEFAULT_PREFS;
  player.conflict = undefined;
  house.line = { state: 'unknown', say: '' };
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('Activity', () => {
  it('goes on in small letters after the name of who watches', async () => {
    house.line = {
      state: 'busy',
      say: 'Kitchen iPad: Beacon',
      watching: 'Ada',
      since: clock.minute - 60,
      card: { key: 'c:us:beacon', kind: 'channel', title: 'Beacon' },
    };
    await open(HouseSheet, { open: true });
    expect(said()).toContain('Ada, on for 1 minute');
  });
});

describe('the question of who gets the connection', () => {
  it('says when the other began by a 24-hour clock', async () => {
    session.prefs = { ...DEFAULT_PREFS, clock24: true };
    // Long enough ago that the time of day is said, not how long.
    const since = new Date(clock.minute * 1000 - 24 * 3600_000);
    since.setHours(20, 30, 0, 0);
    player.conflict = {
      id: 'q',
      title: 'Mila is watching',
      body: '',
      holder: {
        state: 'busy',
        say: '',
        since: since.getTime() / 1000,
        card: { key: 'c:us:beacon', kind: 'channel', title: 'Beacon' },
      },
      options: [],
    };
    await open(ConflictSheet);
    expect(said()).toContain('20:30');
    expect(said()).not.toContain('8:30 PM');
  });
});

describe('Other devices, over the player', () => {
  it('asks what each plays when it is opened, before it says so', async () => {
    const asked = vi.spyOn(data.screens(), 'expire');
    await open(Screens);
    expect(asked).not.toHaveBeenCalled();
    stage.panel = 'screens';
    flushSync();
    expect(asked).toHaveBeenCalled();
  });
});

describe('Quality', () => {
  it('names the choice in small letters inside its sentence', async () => {
    const chose = vi.spyOn(player, 'useQuality').mockImplementation(() => undefined);
    stage.panel = 'quality';
    await open(Quality);
    for (const name of ['Original', 'Audio only']) {
      stage.panel = 'quality';
      flushSync();
      [...document.querySelectorAll<HTMLElement>('[role=radio]')]
        .find((b) => b.querySelector('.t-label')!.textContent === name)!
        .click();
    }
    expect(chose.mock.calls.map((c) => c[1])).toEqual(['Switching to original', 'Switching to audio only']);
  });
});

describe('What is this TV?', () => {
  it('cannot be saved before a name is typed', async () => {
    await open(NameDevice, { device: { addr: '192.0.2.7' } });
    [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === 'Another name')!.click();
    flushSync();
    expect(document.querySelector<HTMLButtonElement>('button[type=submit]')!.disabled).toBe(true);
  });
});
