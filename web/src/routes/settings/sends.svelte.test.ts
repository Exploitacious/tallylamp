// @vitest-environment happy-dom
/** A form writes back only what somebody changed in it: the rest may have been changed on another screen meanwhile. */
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api, data, house, session, type Boot, type House, type Profile, type Services } from '../../lib/api';
import { later } from '../../lib/api/later';
import Connection from './Connection.svelte';
import Online from './Online.svelte';
import PersonEditor from './PersonEditor.svelte';
import Screens from './Screens.svelte';

let close: () => void = () => undefined;

async function settle() {
  for (let i = 0; i < 3; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 10));
  }
}
async function open<P extends Record<string, unknown>>(page: Component<P>, props = {} as P) {
  const up = mount(page, { target: document.querySelector('main')!, props });
  close = () => void unmount(up);
  await settle();
}
const button = (name: string) =>
  [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === name) as HTMLButtonElement;
/** The field under a label, typed into. */
async function type(label: string, value: string) {
  const l = [...document.querySelectorAll('label')].find((x) => x.textContent!.trim() === label)!;
  const field = document.getElementById(l.htmlFor) as HTMLInputElement;
  field.value = value;
  field.dispatchEvent(new Event('input', { bubbles: true }));
  await settle();
}
const press = async (name: string) => {
  button(name).click();
  await settle();
};

beforeEach(() => {
  document.body.innerHTML = '<main></main>';
  vi.stubGlobal('fetch', () => new Promise(() => {}));
});
afterEach(async () => {
  close();
  await new Promise((done) => setTimeout(done, 100));
  session.boot = undefined;
  house.screens = [];
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('the provider connection', () => {
  it('lays the field that was typed in over the connection as it is by then', async () => {
    const h = {
      source: { url: 'http://panel.test', username: 'us', tvUsername: 'tv', hasTv: true },
    } as unknown as House;
    data.house().put(h);
    // The logins were changed on another screen since this page was read.
    vi.spyOn(api, 'house').mockResolvedValue({
      source: { url: 'http://panel.test', username: 'us2', tvUsername: 'tv2', hasTv: true },
    } as unknown as House);
    vi.spyOn(later, 'setupTest').mockResolvedValue({ channels: 1, films: 0, shows: 0 } as never);
    const saved = vi.spyOn(later, 'saveHouse').mockImplementation(async () => h);
    await open(Connection);
    await type('TV app password', 'sofa');
    await press('Test and save');
    expect(saved.mock.calls).toEqual([
      [{ source: { url: 'http://panel.test', username: 'us2', tvUsername: 'tv2', tvPassword: 'sofa' } }],
    ]);
  });
});

describe('the online services', () => {
  const services = {
    subtitles: { on: true, hasKey: true, username: 'ada', hasPassword: true },
    trakt: { on: true, clientId: 'app-1', hasSecret: false, people: [] },
  } as unknown as Services;
  it('send the username and the client ID only when they were changed', async () => {
    vi.spyOn(later, 'services').mockResolvedValue(services);
    const subtitles = vi.spyOn(later, 'saveOpenSubtitles').mockResolvedValue(services);
    const trakt = vi.spyOn(later, 'saveTraktApp').mockResolvedValue(services);
    await open(Online);
    await type('API key', 'new-key');
    await press('Save and test');
    await type('Client secret', 'quiet');
    await press('Save');
    expect(subtitles.mock.calls).toEqual([[{ key: 'new-key' }]]);
    expect(trakt.mock.calls).toEqual([[{ clientSecret: 'quiet' }]]);
  });
});

describe('a profile', () => {
  it('saves what was changed, and leaves the name and color to whoever changed them meanwhile', async () => {
    const ada = { id: 'p1', name: 'Ada', kind: 'adult', color: 'news', hasPin: true } as Profile;
    session.boot = { profiles: [ada] } as unknown as Boot;
    const saved = vi.spyOn(later, 'saveProfile').mockResolvedValue(ada);
    vi.spyOn(session, 'refresh').mockResolvedValue(undefined as never);
    await open(PersonEditor, { open: true, person: ada });
    await type('Name', 'Ada Lane');
    await press('Save');
    expect(saved.mock.calls).toEqual([['p1', { name: 'Ada Lane' }]]);
  });
});

describe('the names of the other TV apps', () => {
  it('are saved over the list as it is by then', async () => {
    const h = { names: [{ addr: '192.0.2.7', name: '' }] } as unknown as House;
    data.house().put(h);
    data.screens().put([]);
    vi.spyOn(later, 'logs').mockResolvedValue([]);
    // Named on another screen since this page was read.
    vi.spyOn(api, 'house').mockResolvedValue({
      names: [
        { addr: '192.0.2.7', name: '' },
        { addr: '192.0.2.8', name: 'Kitchen TV' },
      ],
    } as unknown as House);
    const saved = vi.spyOn(later, 'saveHouse').mockImplementation(async () => h);
    await open(Screens);
    await type('192.0.2.7', 'Den TV');
    await press('Save device names');
    expect(saved.mock.calls).toEqual([
      [
        {
          names: [
            { addr: '192.0.2.7', name: 'Den TV' },
            { addr: '192.0.2.8', name: 'Kitchen TV' },
          ],
        },
      ],
    ]);
  });
});
