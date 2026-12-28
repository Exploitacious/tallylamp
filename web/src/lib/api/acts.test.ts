import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type * as T from './types';

/** Saving preferences against a server that is slow, refuses, or answers in an order nobody wants. */

type Saved = Partial<T.Prefs> & { press?: number };
interface Call {
  body: Saved;
  keepalive: boolean;
  ok: () => void;
  refuse: (say: string) => void;
}
/** What the server has, and every write that reached it. */
let server: T.Prefs;
let calls: Call[];
const switched: string[] = [];

vi.mock('./later', async () => {
  const { ApiError } = await import('./client');
  return {
    later: {
      savePrefs: (body: Saved, o?: { keepalive?: boolean }) =>
        new Promise<T.Prefs>((resolve, reject) => {
          calls.push({
            body: { ...body },
            keepalive: !!o?.keepalive,
            ok: () => {
              const { press: _, ...change } = body; // said beside the preferences, and none of them
              resolve((server = { ...server, ...change }));
            },
            refuse: (say) => reject(new ApiError(400, 'bad_request', say)),
          });
        }),
      chooseProfile: (r: { id: string }) => {
        switched.push(r.id);
        return Promise.resolve(boot(r.id, server));
      },
    },
  };
});

const { prefsSaved, chooseProfile, setPrefs } = await import('./acts');
const { DEFAULT_PREFS, notices, session } = await import('./stores.svelte');
const { leave } = await import('./leftover');

const boot = (profile: string, prefs: T.Prefs): T.Boot =>
  ({
    state: 'pick-profile', // nothing to listen for in a test
    build: 'test',
    now: 1_800_000_000,
    screen: { id: 's1', name: 'Desk' },
    profile: { id: profile, name: profile, kind: 'adult' },
    prefs,
  }) as unknown as T.Boot;

/** The write that is waiting, after whatever was about to be sent has been. */
async function next(): Promise<Call> {
  await vi.waitFor(() => expect(calls.length).toBeGreaterThan(0));
  return calls.shift()!;
}
const settle = () => new Promise((r) => setTimeout(r, 0));

beforeEach(async () => {
  server = { ...DEFAULT_PREFS };
  calls = [];
  switched.length = 0;
  session.boot = boot('sam', server);
  session.prefs = server;
  for (const n of notices.items) notices.close(n.id);
});

afterEach(() => void vi.restoreAllMocks());

describe('a preference that is chosen', () => {
  it('shows at once and is sent at once, so that a reload right after the press loses nothing', async () => {
    const done = setPrefs({ subtitleSize: 200 });
    expect(session.prefs.subtitleSize).toBe(200);
    await settle();
    expect(calls).toHaveLength(1);
    expect(calls[0]).toMatchObject({ body: { subtitleSize: 200 }, keepalive: true });
    calls.shift()!.ok();
    expect(await done).toBe(true);
    expect(server.subtitleSize).toBe(200);
  });

  it('waits its turn while a slow save is on its way, and the newest choice wins', async () => {
    void setPrefs({ subtitleSize: 200 });
    const first = await next();
    void setPrefs({ subtitleSize: 175 });
    void setPrefs({ subtitleSize: 150, clock24: true });
    await settle();
    expect(calls, 'a second write went out beside the first').toHaveLength(0);

    first.ok(); // the older answer arrives after the newer choices
    const second = await next();
    expect(session.prefs.subtitleSize, 'the older answer put the old size back').toBe(150);
    expect(session.prefs.clock24).toBe(true);
    expect(second.body).toEqual({ subtitleSize: 150, clock24: true, press: expect.any(Number) });
    second.ok();
    await prefsSaved();
    expect(server).toMatchObject({ subtitleSize: 150, clock24: true });
    expect(session.prefs).toEqual(server);
  });

  it('stays on screen over an answer about everything that was made before the server had it', async () => {
    void setPrefs({ theme: 'light' });
    const write = await next();
    session.apply(boot('sam', { ...server })); // the old theme, overtaking the save
    expect(session.prefs.theme).toBe('light');
    write.ok();
    await prefsSaved();
    expect(session.prefs.theme).toBe('light');
  });

  it('goes back when the server refuses it, and says why', async () => {
    const done = setPrefs({ picture: '1080' });
    (await next()).refuse('The server is busy.');
    expect(await done).toBe(false);
    expect(session.prefs.picture).toBe(DEFAULT_PREFS.picture);
    expect(notices.items.map((n) => n.say)).toContain('The server is busy.');
  });

  it('keeps a newer choice when an older one is refused', async () => {
    void setPrefs({ picture: '1080', clock24: true });
    const first = await next();
    void setPrefs({ picture: 'save' });
    first.refuse('No.');
    const second = await next();
    // What was refused and not chosen again is back; what was chosen since is on its way.
    expect(session.prefs.clock24).toBe(false);
    expect(session.prefs.picture).toBe('save');
    second.refuse('No.');
    await prefsSaved();
    expect(session.prefs.picture, 'back to what the server has, not to the refused one').toBe(DEFAULT_PREFS.picture);
  });

  it('is called taken although an older one that it replaced was refused', async () => {
    const older = setPrefs({ skipAhead: 15 });
    const first = await next();
    const newer = setPrefs({ skipAhead: 60 });
    first.refuse('No.');
    (await next()).ok();
    expect(await newer, 'its switch would turn back to what the server does not have').toBe(true);
    expect(await older).toBe(false);
  });

  it('is sent before another profile is put on the device', async () => {
    void setPrefs({ autoNext: false });
    const first = await next();
    void setPrefs({ skipBack: 15 });
    const there = chooseProfile('ada');
    await settle();
    expect(switched, 'the profile changed with a save still on its way').toEqual([]);
    first.ok();
    (await next()).ok();
    await there;
    expect(switched).toEqual(['ada']);
    expect(server).toMatchObject({ autoNext: false, skipBack: 15 });
  });

  it('says which press it came from, later for a later one, also when two are on their way at once', async () => {
    vi.spyOn(Date, 'now').mockReturnValue(1_800_000_000_000); // two presses within a millisecond
    void setPrefs({ subtitleSize: 200 });
    const first = await next();
    void setPrefs({ subtitleSize: 150 });
    dispatchEvent(new Event('pagehide'));
    const second = calls.shift()!;
    expect(first.body.press).toBeGreaterThanOrEqual(1_800_000_000_000);
    expect(second.body.press).toBeGreaterThan(first.body.press!);
    second.ok(); // and may get there first: the server goes by the numbers
    first.ok();
    await prefsSaved();
  });

  it('goes back to what the server has when the choice a reload carried over is refused', async () => {
    leave('sam', { subtitleSize: 150 }); // the page before this one had it on the way, and the server never got it
    session.apply(boot('sam', { ...server }));
    expect(session.prefs.subtitleSize, 'shown at once').toBe(150);
    (await next()).refuse('That size was not saved.');
    await prefsSaved();
    expect(session.prefs.subtitleSize, 'the screen keeps a size the server does not have').toBe(100);
    expect(notices.items.map((n) => n.say)).toEqual(['That size was not saved.']);
  });

  it('is sent without waiting its turn when the page goes away', async () => {
    void setPrefs({ autoNext: false });
    const first = await next();
    void setPrefs({ skipAhead: 60 });
    dispatchEvent(new Event('pagehide'));
    expect(calls).toHaveLength(1);
    expect(calls[0]).toMatchObject({ body: { skipAhead: 60 }, keepalive: true });
    calls.shift()!.ok();
    first.ok();
    await prefsSaved();
    await settle();
    expect(calls, 'it was sent twice').toHaveLength(0);
  });
});
