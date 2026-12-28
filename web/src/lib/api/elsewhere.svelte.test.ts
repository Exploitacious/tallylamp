// @vitest-environment happy-dom
/**
 * The same rule on the pages that say something with a button of their own (notices.svelte.test.ts): what another tab,
 * device or person made untrue goes, and what this device's own press reads back stays.
 */
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import GuideLists from '../../routes/settings/GuideLists.svelte';
import Likes from '../../routes/settings/Likes.svelte';
import Screens from '../../watch/Screens.svelte';
import { stage } from '../../watch/stage.svelte';
import { scopeMenu } from '../channels/scopeMenu';
import { clearCache } from './cache.svelte';
import { api } from './client';
import { later } from './later';
import { data } from './resources';
import { marks, notices, session } from './stores.svelte';
import { tell } from './turns';
import type * as T from './types';

vi.mock('../player', () => ({
  player: {
    card: { key: 'c:a', kind: 'channel', title: 'Lumen' },
    session: { key: 'c:a' },
    other: {},
    here: () => ({ key: 'c:a' }),
    pause: () => undefined,
    resume: () => undefined,
    stop: async () => undefined,
  },
}));

async function settle() {
  for (let i = 0; i < 4; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 0));
  }
  flushSync();
}
const said = () => notices.items.map((n) => n.say);
let shown: ReturnType<typeof mount>[] = [];
function show(what: Component) {
  shown.push(mount(what, { target: document.body }));
}
const press = (words: string) =>
  [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === words)!.click();

beforeEach(() => vi.stubGlobal('fetch', () => new Promise(() => {})));
afterEach(async () => {
  shown.forEach((x) => void unmount(x));
  shown = [];
  stage.panel = '';
  notices.items = [];
  marks.clear();
  await settle();
  document.body.innerHTML = '';
  clearCache();
  session.prefs = {} as T.Prefs;
  // A sheet that closes steps back in the browser's history a moment later.
  await new Promise((done) => setTimeout(done, 100));
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('a list of the guide that was hidden', () => {
  it('loses its Undo once it is shown again from elsewhere', async () => {
    const list = { id: 's1', name: 'Sunday', kind: 'group' } as T.Scope;
    let lists: T.Scope[] = [list];
    vi.spyOn(api, 'scopes').mockImplementation(async () => structuredClone(lists));
    vi.spyOn(later, 'chooseScope').mockImplementation(async () => void (lists = []));
    data.scopes().put(lists);
    const hide = scopeMenu(list).find((i) => i && i.label === 'Hide list') as { run: () => void };
    hide.run();
    await settle();
    await data.scopes().refresh();
    await settle();
    expect(said()).toEqual(['Sunday is hidden.']);
    data.scopes().put([list]);
    await settle();
    expect(said()).toEqual([]);
  });
});

describe('the reset of the watch time', () => {
  it('loses its Undo once it is reset again on another device', async () => {
    session.prefs = { watchedFrom: 5 } as T.Prefs;
    vi.spyOn(later, 'savePrefs').mockImplementation(async (p) => ({ ...session.prefs, ...p }) as T.Prefs);
    vi.spyOn(later, 'hidden').mockImplementation(() => new Promise(() => undefined));
    show(GuideLists as Component);
    await settle();
    press('Reset');
    await settle();
    expect(said()).toEqual(['Channel watch time reset.']);
    session.prefs = { ...session.prefs, watchedFrom: session.prefs.watchedFrom! + 60 };
    await settle();
    expect(said()).toEqual([]);
  });
});

describe('the ratings that were cleared', () => {
  it('take what was said of one of them, with its Undo', async () => {
    const taste = {
      more: [{ key: 'm:lamp', kind: 'film', title: 'Lamp' }],
      less: [],
      genres: [],
      offer: [],
      allGenres: [],
      from: 1,
    };
    vi.stubGlobal('fetch', async (url: string, o?: { method?: string }) =>
      o?.method === 'DELETE'
        ? new Response(null, { status: 204 })
        : new Response(JSON.stringify(url.endsWith('taste') ? taste : {})),
    );
    session.prefs = {} as T.Prefs;
    show(Likes as Component);
    await settle();
    // Of a title that the page's lists do not have yet: said since they were read.
    tell('You’ll see more like Kite.', () => undefined, ['taste/m:kite']);
    press('Reset feedback');
    await settle();
    press('Clear ratings');
    await settle();
    expect(said()).toEqual(['Your ratings are cleared.']);
  });
});

describe('what was sent to another device', () => {
  const tv = (playing?: string) =>
    ({
      id: 's2',
      name: 'Den TV',
      kind: 'tv',
      online: true,
      ...(playing ? { playing: { key: playing, kind: 'channel', title: playing } } : {}),
    }) as T.Screen;
  it('cannot be brought back once that device plays something else', async () => {
    let screens = [tv()];
    vi.spyOn(api, 'screens').mockImplementation(async () => structuredClone(screens));
    vi.spyOn(later, 'command').mockImplementation(async () => void (screens = [tv('c:a')]));
    data.screens().put(screens);
    stage.panel = 'screens';
    show(Screens as Component);
    await settle();
    press('Play there');
    await settle();
    data.screens().put([tv('c:a')]);
    await settle();
    expect(said()).toEqual(['Playing Lumen on Den TV.']);
    data.screens().put([tv('c:b')]);
    await settle();
    expect(said()).toEqual([]);
  });
});
