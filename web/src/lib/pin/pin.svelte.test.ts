import type { Window } from 'happy-dom';
import { afterAll, afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { data, marks, resource, session } from '../api';
import { events } from '../api/events.svelte';
import { later } from '../api/later';
import { STALE, wire } from '../api/stores.svelte';
import type { Boot, Recording } from '../api/types';
import { again, channelsChanged } from '../channels/edit';
import { remove } from '../../routes/library/recordings';
import { askPin, keyOf } from '.';

// happy-dom really asks localhost:3000 for what the app asks its server, and whatever answers there would be part of the test.
// Nobody answers here, also after a test: what is asked again later must find the same. Anything that gets past is counted.
const nobody = async () => new Response('{}', { status: 503 });
const out: string[] = [];
(window as unknown as Window).happyDOM.settings.fetch.interceptor = {
  beforeAsyncRequest: async ({ request }) => {
    out.push(request.url);
    throw new Error('a test asks no real server');
  },
};
vi.stubGlobal('fetch', nobody);
afterAll(() => expect(out).toEqual([]));

const shut = "This is locked. A grown-up's PIN opens it.";
interface Asked {
  method: string;
  path: string;
  body: Record<string, unknown>;
}
/** A server where one thing is locked until a PIN was typed for it, as on a screen that asks every time. */
function house(key: string, said = true) {
  const asked: Asked[] = [];
  let open = '';
  vi.stubGlobal('fetch', async (url: string, init: RequestInit) => {
    const path = url.replace(/^.*\/api\//, '');
    const body = JSON.parse((init.body as string | undefined) ?? '{}') as Record<string, unknown>;
    asked.push({ method: init.method!, path, body });
    if (path === 'unlock') {
      open = String(body.key);
      return new Response(JSON.stringify({ minutes: 0, start: false, settings: false, asks: true, pin: true }));
    }
    if (path.startsWith('boot')) return new Response('{}', { status: 503 });
    if (open !== key)
      return new Response(JSON.stringify({ error: { code: 'locked', message: shut, ...(said ? { key } : {}) } }), {
        status: 403,
      });
    return new Response(null, { status: 204 });
  });
  return asked;
}
async function type(pin: string) {
  await vi.waitFor(() => expect(document.querySelector('dialog, [role=dialog]')).not.toBeNull());
  await new Promise((done) => setTimeout(done, 20));
  for (const k of [...pin, 'Enter'])
    (document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }));
}
const sent = (all: Asked[]) =>
  all.filter((a) => !/^(boot|recordings$)/.test(a.path)).map((a) => `${a.method} ${a.path}`);

beforeEach(() => {
  session.boot = {
    state: 'ready',
    profile: { id: 'sam', name: 'Sam', kind: 'adult', color: 'news' },
  } as unknown as Boot;
});
afterEach(async () => {
  await new Promise((done) => setTimeout(done, 700)); // the pad slides away, and takes its step in the history with it
  expect(document.querySelector('dialog, [role=dialog]')).toBeNull();
  vi.stubGlobal('fetch', nobody); // not the real one: a refused boot is asked again, after the test is over
});

describe('the pad', () => {
  // A recording goes by its number alone and a jump by a moment: neither says a key, and the pad did not either.
  for (const [name, key, work] of [
    ['stopping a recording', 'r:5', () => later.stopRecording(5)],
    ['deleting one', 'r:5', () => later.removeRecording(5)],
    ['ending a series', 'c:us:cnn', () => later.endSeries(3)],
  ] as const)
    it(`types the PIN for what the server says it is for: ${name}`, async () => {
      const asked = house(key);
      const done = work();
      await type('1234');
      await done;
      expect(asked.find((a) => a.path === 'unlock')?.body).toEqual({ pin: '1234', what: 'channels', key });
      const all = sent(asked);
      expect([all.length, all[1], all[0]]).toEqual([3, 'POST unlock', all[2]]);
    });
  it('goes by what was pressed when nobody says it', () => {
    expect(keyOf({ channel: 'c:cnn' }, { code: 'locked', message: '', key: 'e:game' })).toBe('e:game');
    expect(keyOf({ channel: 'c:cnn' }, { code: 'locked', message: '' })).toBe('c:cnn');
  });
  it('comes when a locked recording is deleted, not when that is sent', async () => {
    const asked = house('c:us:cnn');
    const r = { id: 5, state: 'done', channel: 'c:us:cnn', channelName: 'CNN', start: 1, stop: 2 };
    void remove({ ...r, card: { key: 'r:5', kind: 'recording', title: 'Locked', lock: 'shut' } } as Recording);
    await type('1234');
    await vi.waitFor(() => expect(marks.gone('recording/5')).toBe(true));
    expect(sent(asked)).toEqual(['POST unlock']);
    await marks.flush();
    expect(sent(asked)).toEqual(['POST unlock', 'DELETE recordings/5']);
  });
});

describe('the pad while the same is unlocked in another tab', () => {
  const locks = (l: object) => (session.boot = { ...session.boot, locks: { any: true, asks: true, ...l } } as Boot);
  const said = () => document.querySelector('dialog')?.textContent ?? '';
  it('goes by itself where it stands before a page', async () => {
    locks({ settings: true });
    const answer = askPin('Enter an adult PIN to see household settings.', 'settings', undefined, true);
    await vi.waitFor(() => expect(said()).toContain('household settings'));
    locks({ settings: true, door: true });
    expect(await answer).toBe(true);
  });
  it('does what was pressed only after another press', async () => {
    locks({ settings: true });
    const done = vi.fn();
    const answer = askPin('Enter an adult PIN to continue.', 'channels').then(done);
    await vi.waitFor(() => expect(said()).toContain('to continue'));
    locks({ settings: true, door: true }); // something else, not the channels
    await new Promise((later) => setTimeout(later, 30));
    expect(said()).toContain('to continue');
    locks({ open: true });
    await vi.waitFor(() => expect(said()).toContain('This is unlocked now.'));
    expect(done).not.toHaveBeenCalled();
    const go = [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === 'Continue')!;
    await vi.waitFor(() => expect(document.activeElement).toBe(go));
    go.click();
    await answer;
    expect(done).toHaveBeenCalledWith(true);
  });
  it('goes without an answer when somebody else is here', async () => {
    locks({ settings: true });
    const answer = askPin('Enter an adult PIN to continue.', 'settings');
    await vi.waitFor(() => expect(said()).toContain('to continue'));
    session.boot = { ...session.boot, profile: { id: 'ada', name: 'Ada', kind: 'adult', color: 'news' } } as Boot;
    expect(await answer).toBe(false);
  });
});

describe('a lock on another screen', () => {
  it('makes every answer old that is on this one', () => {
    let hear: ((e: unknown) => void) | undefined;
    vi.spyOn(events, 'on').mockImplementation(((name: string, fn: (e: unknown) => void) => {
      if (name === 'changed') hear = fn;
      return () => undefined;
    }) as never);
    const off = wire();
    const names = [
      ...new Set(Object.values(STALE).flat()),
      'guide?scope=all',
      'search?q=x',
      'line/log',
      'events?when=now',
    ];
    const old = (what: () => void) =>
      names.filter((n) => {
        const spy = vi.spyOn(
          resource(n, () => Promise.resolve(1)),
          'expire',
        );
        what();
        const was = spy.mock.calls.length > 0;
        spy.mockRestore();
        return was;
      });
    expect(data.recordings()).toBeDefined();
    expect(names).toContain('recordings');
    for (const what of ['channels', 'locks', 'profiles', 'all'])
      expect(
        old(() => hear!({ what })),
        what,
      ).toEqual(names);
    expect(old(() => hear!({ what: 'follows' }))).toEqual(['library', 'home', 'events', 'events?when=now']);
    expect(old(channelsChanged)).toEqual(names);
    off();
  });
});

describe('a group that was deleted', () => {
  const g = { id: 'house:2', name: 'Late', kind: 'house', count: 1, keys: ['c:a'] };
  it('comes back with its lock', () => {
    expect(again({ ...g, locked: true })).toEqual({ name: 'Late', keys: ['c:a'], locked: true });
    expect(again(g)).toEqual({ name: 'Late', keys: ['c:a'] });
  });
});
