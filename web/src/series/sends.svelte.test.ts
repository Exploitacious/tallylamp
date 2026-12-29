// @vitest-environment happy-dom
/** The forms of series and lists save what was changed in them over what there is by then. */
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import ListSheet from '../frame/ListSheet.svelte';
import { data, type Library, type Scope, type Series } from '../lib/api';
import { clearCache } from '../lib/api/cache.svelte';
import { lists } from '../lib/lists.svelte';
import SeriesSheet from './SeriesSheet.svelte';

// The pad for a PIN, typed right.
const pin = vi.hoisted(() => vi.fn(async () => true));
vi.mock('../lib/pin', () => ({ asked: pin }));

let close: () => void = () => undefined;
/** What the server answers by method and path; the rest is never answered. */
let server: Record<string, () => unknown>;
let sent: [string, unknown][];

async function settle() {
  for (let i = 0; i < 4; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 10));
  }
}
async function open<P extends Record<string, unknown>>(sheet: Component<P>, props: P) {
  const up = mount(sheet, { target: document.querySelector('main')!, props });
  close = () => void unmount(up);
  await settle();
}
const button = (name: string) =>
  [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === name) as HTMLButtonElement;

beforeEach(() => {
  document.body.innerHTML = '<main></main>';
  server = {};
  sent = [];
  vi.stubGlobal('fetch', async (url: string, o: RequestInit) => {
    // A write goes out under a name of its own (`?press=`), which is not what these are about.
    const at = `${o.method} ${url.replace(/^.*?api\//, '').replace(/\?press=\w+$/, '')}`;
    if (o.method !== 'GET') sent.push([at, JSON.parse(o.body as string)]);
    const answer = server[at];
    return answer ? new Response(JSON.stringify(answer())) : new Promise(() => undefined);
  });
});
afterEach(async () => {
  close();
  lists.adding = undefined;
  // A sheet that closes steps back in the browser's history a moment later (router, LAYER_GRACE): not after the page is gone.
  await new Promise((done) => setTimeout(done, 100));
  clearCache();
  pin.mockClear();
  vi.unstubAllGlobals();
});

const channel = { key: 'c:a', kind: 'channel', title: 'Lumen' };
const series = (rule: object, lock?: string) =>
  ({
    id: 7,
    title: 'Mirror',
    channel: 'c:a',
    card: { ...channel, ...(lock ? { lock } : {}) },
    rule: { channel: 'c:a', title: 'Mirror', nights: [1], padStart: 1, padStop: 5, ...rule },
  }) as unknown as Series;
const writes = () => sent.filter(([at]) => at.startsWith('PUT'));

describe('the form of a series', () => {
  /** New episodes only is switched off and saved; meanwhile the server has `has`. */
  async function save(has: Series[]) {
    server['GET series'] = () => [has.length > 1 ? has.shift() : has[0]];
    server['PUT series/7'] = () => series({});
    await open(SeriesSheet, { seed: { series: series({}) }, onclose: () => undefined });
    [...document.querySelectorAll<HTMLElement>('[role=switch]')]
      .find((s) => s.textContent!.includes('New episodes only'))!
      .click();
    await settle();
    button('Save').click();
    await settle();
  }

  it('saves what was changed in it over the rule as it is by then', async () => {
    // Somebody else gave it priority and another night since this form was filled.
    await save([series({ nights: [1, 3], must: true })]);
    expect(writes()).toEqual([
      [
        'PUT series/7',
        { channel: 'c:a', title: 'Mirror', nights: [1, 3], padStart: 1, padStop: 5, must: true, every: true },
      ],
    ]);
  });
  it('asks for the PIN before it would save over a locked rule', async () => {
    const veiled = series({ title: 'Locked', nights: undefined }, 'shut');
    await save([veiled, series({})]);
    expect(pin).toHaveBeenCalledOnce();
    expect(writes()).toEqual([
      ['PUT series/7', { channel: 'c:a', title: 'Mirror', nights: [1], padStart: 1, padStop: 5, every: true }],
    ]);
  });
  it('offers no times of its own before the household’s are known', async () => {
    await open(SeriesSheet, {
      seed: { title: 'Mirror', channel: channel as never },
      onclose: () => undefined,
    });
    button('More options').click();
    await settle();
    expect(document.body.textContent).toContain('Record even if someone is watching');
    expect(document.body.textContent).not.toContain('Start early');
  });
});

describe('the sheet of channel lists', () => {
  it('puts a channel on the list as it is by then', async () => {
    const list = { id: 'list:1', name: 'Kitchen', kind: 'personal', count: 1, keys: ['c:a'] } as Scope;
    data.library().put({ lists: [list] } as unknown as Library);
    // Renamed and filled further on another screen.
    server['GET lists'] = () => [{ ...list, name: 'Den', count: 2, keys: ['c:a', 'c:b'] }];
    server['PUT lists/list%3A1'] = () => list;
    lists.adding = { keys: ['c:c'], what: 'Lumen' };
    await open(ListSheet, {});
    document.querySelector<HTMLElement>('[role=checkbox]')!.click();
    await settle();
    expect(writes()).toEqual([['PUT lists/list%3A1', { name: 'Den', keys: ['c:a', 'c:b', 'c:c'] }]]);
  });
});
