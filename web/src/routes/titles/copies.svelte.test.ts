// @vitest-environment happy-dom
/** What the Versions sheet says of a version goes by what the server says in its fields, and only of what is so. */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { notices, type CopyLine, type TitlePage } from '../../lib/api';
import { clearCache } from '../../lib/api/cache.svelte';
import { api } from '../../lib/api/client';
import { later } from '../../lib/api/later';
import { data } from '../../lib/api/resources';
import { menu } from '../../lib/ui';
import CopySheet from './CopySheet.svelte';

let close: () => void;
const copy = (more: Partial<CopyLine>): CopyLine => ({ source: 'a', label: 'English', rawName: 'Lamp', ...more });

beforeEach(() => {
  document.body.innerHTML = '<main></main>';
  vi.stubGlobal('fetch', () => new Promise(() => {}));
});
afterEach(async () => {
  close();
  // A sheet that closes steps back in the browser's history a moment later (router, LAYER_GRACE): not after the page is gone.
  await new Promise((done) => setTimeout(done, 100));
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  notices.items = [];
  clearCache();
});

async function open(copies: CopyLine[]) {
  const page = { title: { key: 'm:lamp' }, card: { key: 'm:lamp', kind: 'film', title: 'Lamp' }, copies } as TitlePage;
  const sheet = mount(CopySheet, {
    target: document.querySelector('main')!,
    props: { open: true, page, onplay: () => undefined },
  });
  close = () => void unmount(sheet);
  flushSync();
  await tick();
  return document.body.textContent!.replace(/\s+/g, ' ');
}

describe('Versions', () => {
  it('says which one is taken, not that it is playing', async () => {
    const said = await open([copy({ best: true, why: 'Only version available.' })]);
    expect(said).toContain('Selected by default. Only version available.');
    expect(said).not.toContain('Playing now');
  });
  it('does not call their own choice the default', async () => {
    const said = await open([copy({ best: true, picked: true, why: 'You selected this version.' })]);
    expect(said).toContain('You selected this version.');
    expect(said).not.toContain('Selected by default');
  });
  it('marks a recording made in a theater, whatever its name says', async () => {
    const said = await open([copy({ theater: true }), copy({ source: 'b', label: 'French' })]);
    expect(said.match(/Recorded in a movie theater\./g)).toHaveLength(1);
  });
});

describe('a version put elsewhere', () => {
  async function settle() {
    for (let i = 0; i < 4; i++) {
      flushSync();
      await tick();
      await new Promise((done) => setTimeout(done, 0));
    }
    flushSync();
  }
  const said = () => notices.items.map((n) => n.say);
  const two = () => [copy({}), copy({ source: 'b', label: 'French', rawName: 'Lampe' })];
  const title = (key: string, copies: CopyLine[]) =>
    ({ title: { key }, card: { key, kind: 'film', title: key }, copies }) as TitlePage;
  /** What the server has of each title. */
  function server(pages: Record<string, CopyLine[]>) {
    vi.spyOn(api, 'title').mockImplementation(async (key) => title(key, structuredClone(pages[key] ?? [])));
  }
  const click = (words: string) =>
    [...document.querySelectorAll('button')].find((b) => b.textContent!.replace(/\s+/g, ' ').includes(words))!.click();

  it('loses the Undo of a split once somebody else has joined it again', async () => {
    const pages = { 'm:lamp': two() };
    server(pages);
    vi.spyOn(later, 'regroup').mockImplementation(async () => void pages['m:lamp'].pop());
    await open(two());
    document.querySelector<HTMLButtonElement>('[aria-label="More for French"]')!.click();
    await settle();
    menu.now!.items.find((i) => i && i.label === 'Split into a separate movie')!.run!();
    menu.close();
    await settle();
    await data.title('m:lamp').refresh();
    await settle();
    expect(said()).toEqual(['“Lampe” is now a separate movie.']);
    data.title('m:lamp').put(title('m:lamp', two()));
    await settle();
    expect(said()).toEqual([]);
  });

  it('loses the Undo of a merge once one of its versions has left again', async () => {
    const pages = { 'm:lantern': [...two()] };
    server(pages);
    vi.spyOn(later, 'regroup').mockResolvedValue(undefined);
    vi.spyOn(api, 'search').mockResolvedValue({
      groups: [{ id: 'films', cards: [{ key: 'm:lantern', kind: 'film', title: 'Lantern' }] }],
    } as unknown as Awaited<ReturnType<typeof api.search>>);
    await open(two());
    click('Merge with another movie');
    await settle();
    const field = document.querySelector<HTMLInputElement>('input')!;
    field.value = 'lantern';
    field.dispatchEvent(new Event('input', { bubbles: true }));
    await settle();
    click('Lantern');
    await settle();
    await data.title('m:lantern').refresh();
    await settle();
    expect(said()).toEqual(['Merged into Lantern.']);
    data.title('m:lantern').put(title('m:lantern', two().slice(0, 1)));
    await settle();
    expect(said()).toEqual([]);
  });
});
