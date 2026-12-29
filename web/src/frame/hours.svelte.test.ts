// @vitest-environment happy-dom
/**
 * A recording by hand that nobody named goes by its channel. Wherever its name shows, its hours stand beside it: they are
 * what tells it from another one of that channel.
 */
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearCache } from '../lib/api/cache.svelte';
import { data } from '../lib/api/resources';
import { house, notices } from '../lib/api/stores.svelte';
import { later } from '../lib/api/later';
import type * as T from '../lib/api/types';

const start = new Date().setHours(0, 5, 0, 0) / 1000; // today, whenever the test runs
const card: T.Card = { key: 'r:1', kind: 'recording', title: 'Marigold', sub: 'Marigold', starts: start };
vi.mock('../lib/player', () => ({
  player: {
    status: 'ended',
    tune: undefined,
    credits: true,
    session: { id: 's1' },
    duration: 0,
    position: 0,
    target: { key: 'r:1' },
    asSlot: () => undefined,
    sleep: { choice: 'off' },
    here: () => ({ key: 'r:1' }),
    other: {},
    pause: () => undefined,
    resume: () => undefined,
    stop: async () => undefined,
  },
}));
const { player } = (await import('../lib/player')) as unknown as { player: Record<string, unknown> };
player.card = card;
player.next = { ...card, key: 'r:2', starts: start - 86_400 };
const { stage } = await import('../watch/stage.svelte');
const { second } = await import('../watch/second/second.svelte');
const { default: Screens } = await import('../watch/Screens.svelte');
const { default: Second } = await import('../watch/second/Second.svelte');
const { default: MiniPlayer } = await import('./MiniPlayer.svelte');
const { default: HouseSheet } = await import('./HouseSheet.svelte');
const { default: End } = await import('../watch/End.svelte');
const { default: NextUp } = await import('../watch/NextUp.svelte');
const { default: WideCard } = await import('../lib/ui/WideCard.svelte');
const { default: Continue } = await import('../routes/library/Continue.svelte');
const { default: TopAnswer } = await import('../routes/search/TopAnswer.svelte');

const made: object[] = [];
async function show<P extends Record<string, unknown>>(of: Component<P>, props: P): Promise<string> {
  made.push(mount(of, { target: document.body, props }));
  for (let i = 0; i < 3; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 0));
  }
  return document.body.textContent!.replace(/\s+/g, ' ');
}
const halfway = { ...card, progress: { pos: 600, dur: 660, updated: start } };

beforeEach(() => vi.stubGlobal('fetch', () => new Promise(() => undefined)));
afterEach(async () => {
  await Promise.all(made.splice(0).map((m) => unmount(m)));
  document.body.innerHTML = '';
  clearCache();
  vi.unstubAllGlobals();
});

describe('a recording that goes by its channel', () => {
  it('has its hour on the small player', async () => {
    expect(await show(MiniPlayer, {})).toContain('Marigold 12:05 AM');
  });
  it('is named with its hour when it is over', async () => {
    expect(await show(End, {})).toContain('Marigold at 12:05 AM');
  });
  it('says which one comes next', async () => {
    expect(await show(NextUp, { raised: false })).toContain('Next, yesterday at 12:05 AM');
  });
  it('has its hour in Continue watching, also beside what is left of it', async () => {
    expect(await show(Continue, { cards: [halfway] })).toContain('12:05 AM, 1 minute left');
  });
  it('has its hour on a wide tile that says what is left', async () => {
    expect(await show(WideCard, { card: halfway })).toContain('12:05 AM, 1 minute left');
  });
  it('has its hour as the top answer of a search', async () => {
    expect(await show(TopAnswer, { card, onopen: () => {}, ondone: () => {} })).toContain('12:05 AM');
  });
  it('is named with its hour where another device plays it', async () => {
    house.screens = [{ id: 'tv', name: 'Living room TV', kind: 'tv', online: true, playing: card }];
    expect(await show(HouseSheet, { open: true })).toContain('Marigold at 12:05 AM');
  });
  it('is named with its hour where it is sent to another device, and in the list of them', async () => {
    vi.spyOn(later, 'command').mockResolvedValue(undefined);
    const tv: T.Screen = { id: 'tv', name: 'Living room TV', kind: 'tv', online: true, playing: card };
    house.screens = [tv];
    data.screens().put([tv]);
    stage.panel = 'screens';
    expect(await show(Screens, {})).toContain('Living room TV Marigold at 12:05 AM');
    [...document.querySelectorAll('button')].find((b) => b.textContent!.includes('Play there'))!.click();
    await new Promise((done) => setTimeout(done, 0));
    expect(notices.items.map((n) => n.say)).toEqual(['Playing Marigold at 12:05 AM on Living room TV.']);
    stage.panel = '';
    notices.items = [];
  });
  it('is named with its hour while it comes in as the second video', async () => {
    second.show(card, { key: card.key });
    expect(await show(Second, {})).toContain('Marigold at 12:05 AM');
    second.close();
  });
});
