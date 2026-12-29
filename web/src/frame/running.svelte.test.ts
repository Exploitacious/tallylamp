// @vitest-environment happy-dom
/**
 * A running recording is called by its booking and ends when the recorder lets go: the lamp, Home, Activity and the question
 * about the connection all say that, and none of them puts the broadcast's name or end in its place.
 */
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { house } from '../lib/api/stores.svelte';
import type * as T from '../lib/api/types';
import { mediaSession } from '../lib/player/device.svelte';
import { player } from '../lib/player';
import PosterCard from '../lib/ui/PosterCard.svelte';
import RowCard from '../lib/ui/RowCard.svelte';
import WideCard from '../lib/ui/WideCard.svelte';
import { menu } from '../lib/ui';
import { bindMenus } from '../lib/ui/menu.svelte';
import Lead from '../routes/home/Lead.svelte';
import TopAnswer from '../routes/search/TopAnswer.svelte';
import ConflictSheet from './ConflictSheet.svelte';
import HouseSheet from './HouseSheet.svelte';
import LampButton from './LampButton.svelte';

/** Tomorrow by this machine's clock, so that the hours read the same wherever this runs. */
const at = (h: number, m = 0) => {
  const d = new Date();
  d.setDate(d.getDate() + 1);
  d.setHours(h, m, 0, 0);
  return d.getTime() / 1000;
};
const channel: T.Card = {
  key: 'c:a',
  kind: 'channel',
  title: 'Chapel Light',
  on: { title: 'Station and Bargain', start: at(5), stop: at(6) },
};
const booking = (title: string, more: Partial<T.Recording> = {}) =>
  ({
    id: 7,
    channel: 'c:a',
    channelName: 'Chapel Light',
    start: at(5, 23),
    stop: at(5, 37),
    until: at(5, 42),
    state: 'recording',
    card: { key: 'r:7', kind: 'recording', title, sub: 'Chapel Light' },
    ...more,
  }) as T.Recording;
const running = (r: T.Recording): T.Line => ({
  state: 'busy',
  use: 'recording',
  say: `Recording ${r.part ? 'part: ' : ''}${r.card.title}`,
  card: channel,
  until: r.until!,
  recording: r,
});
const part = booking('Chapel Light', { part: 'Station and Bargain' });

const made: object[] = [];
const settle = async () => {
  for (let i = 0; i < 3; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 5));
  }
};
async function show<P extends Record<string, unknown>>(of: Component<P>, props: P): Promise<string> {
  made.push(mount(of, { target: document.body, props }));
  await settle();
  return document.body.textContent!.replace(/\s+/g, ' ');
}
beforeEach(() => vi.stubGlobal('fetch', () => new Promise(() => undefined)));
afterEach(async () => {
  menu.close();
  await Promise.all(made.splice(0).map((m) => unmount(m)));
  document.body.innerHTML = '';
  house.line = { state: 'unknown', say: '' };
  player.conflict = undefined;
  vi.unstubAllGlobals();
});

describe('a recording of a part, on its way', () => {
  it('is said by the lamp with its end', async () => {
    house.line = running(part);
    expect(await show(LampButton, { onpress: () => undefined })).toContain(
      'Recording part: Chapel Light until 5:42 AM',
    );
    expect(document.querySelector('button')!.getAttribute('aria-label')).toBe(
      'Recording part: Chapel Light until 5:42 AM. Open Activity',
    );
  });

  it('leads Home under its own name, without the end of the broadcast', async () => {
    house.line = running(part);
    const lead = { card: channel, reason: 'Recording now', action: 'Join', plot: 'A broadcast about a station.' };
    const said = await show(Lead, { lead });
    expect(document.querySelector('h2')!.textContent!.trim()).toBe('Chapel Light');
    expect(said).toContain('Part of Station and Bargain');
    expect(said).toContain('Until 5:42 AM');
    expect(said).not.toMatch(/left|6:00|A broadcast about/);
  });

  it('keeps what the program is about where the booking is the program', async () => {
    house.line = running(booking('Station and Bargain', { until: at(6, 5) }));
    const lead = { card: channel, reason: 'Recording now', action: 'Join', plot: 'A broadcast about a station.' };
    const said = await show(Lead, { lead });
    expect(document.querySelector('.facts')!.textContent).toMatch(/Chapel Light\s*Until 6:05 AM/);
    expect(said).toContain('A broadcast about a station.');
    expect(said).not.toContain('left');
  });

  it('is in Activity under its own name and end, and the next one names its channel once', async () => {
    const next = booking('Lumen', { id: 8, channelName: 'Lumen', start: at(11, 20), state: 'scheduled' });
    house.line = { ...running(part), since: at(5, 23), next };
    const said = await show(HouseSheet, { open: true });
    expect(document.querySelector('.what .t-head')!.textContent).toBe('Chapel Light');
    expect(said).toContain('Recording a part until 5:42 AM');
    expect(said).toContain('Part of Station and Bargain');
    expect(said).toContain('Recording tomorrow at 11:20 AM');
    expect(said).not.toMatch(/minutes? left|on Lumen/);
  });

  it('names the channel of a next one that goes by another name', async () => {
    house.line = { state: 'free', say: '', next: booking('Evening Quiz', { start: at(20), channelName: 'Lumen' }) };
    expect(await show(HouseSheet, { open: true })).toContain('Recording tomorrow at 8:00 PM on Lumen');
  });

  it('is what the question about the connection shows beside its words', async () => {
    const holder = running(part);
    player.conflict = { id: 'q', title: 'Recording part: Chapel Light until 5:42 AM', body: '', holder, options: [] };
    house.line = holder;
    expect(await show(ConflictSheet, {})).not.toContain('Station and Bargain');
  });
});

describe('a recording nobody named, once it is here', () => {
  const card: T.Card = {
    key: 'r:1',
    kind: 'recording',
    title: 'Chapel Light',
    sub: 'Chapel Light',
    starts: at(5, 23),
    seen: true,
  };
  const heading = async () => {
    const off = bindMenus();
    document
      .querySelector('[data-item], section')!
      .dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }));
    await settle();
    off();
    return menu.now?.title;
  };

  it('has its hour and the watched mark on a poster', async () => {
    const said = await show(PosterCard, { card });
    expect(said).toContain('Tomorrow 5:23 AM');
    expect(said).toContain('Watched');
    expect(await heading()).toBe('Chapel Light at 5:23 AM');
    expect(document.querySelector('a')!.textContent).toContain('Watched');
  });

  it.each([
    ['a wide tile', WideCard],
    ['a row', RowCard],
    ['the top answer of a search', TopAnswer],
  ] as const)('says its hour over the menu of %s', async (_, of) => {
    await show(of as unknown as Component<Record<string, unknown>>, { card, onopen: () => {}, ondone: () => {} });
    expect(await heading()).toBe('Chapel Light at 5:23 AM');
  });

  it('gives the lock screen its hour, not its name twice', () => {
    let shown: { artist?: string } = {};
    vi.stubGlobal(
      'MediaMetadata',
      class {
        constructor(of: { artist?: string }) {
          shown = of;
        }
      },
    );
    Object.defineProperty(navigator, 'mediaSession', {
      configurable: true,
      value: { setActionHandler: () => undefined },
    });
    mediaSession(card, undefined, {} as never, { next: false, prev: false, live: false, pip: undefined });
    expect(shown.artist).toBe('Tomorrow 5:23 AM');
    delete (navigator as { mediaSession?: unknown }).mediaSession;
  });
});

describe('a recording nobody named, while it runs', () => {
  it('has its booked hour and when it ends on its tile', async () => {
    const on = { title: 'Chapel Light', start: at(5, 23), stop: at(5, 42) };
    const card: T.Card = {
      key: 'r:1',
      kind: 'recording',
      title: 'Chapel Light',
      sub: 'Chapel Light',
      starts: on.start,
      on,
    };
    expect(await show(WideCard, { card })).toContain('5:23 to 5:42 AM');
  });
});
