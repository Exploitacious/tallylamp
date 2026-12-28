// @vitest-environment happy-dom
/** A group moved twice before the server has answered the first move. */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterAll, afterEach, describe, expect, it, vi } from 'vitest';
import { clearCache } from '../../../lib/api/cache.svelte';
import { later, laterData } from '../../../lib/api/later';
import { notices, type Group, type GroupRules, type Groups as Page } from '../../../lib/api';
import { menu } from '../../../lib/ui';
import Groups from './Groups.svelte';

let close: () => void = () => undefined;
afterEach(() => {
  close();
  notices.items = [];
  clearCache();
  document.body.innerHTML = '';
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});
// A closed menu gives up its history entry a moment later: not after the test's page is gone.
afterAll(() => new Promise((done) => setTimeout(done, 100)));
async function settle() {
  for (let i = 0; i < 3; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 0));
  }
  flushSync();
}

describe('the order of the groups', () => {
  it('keeps the first move when a second follows at once', async () => {
    const groups = ['One', 'Two', 'Three'].map((name) => ({ id: name, name, kind: 'house', count: 1 }) as Group);
    const page = (keys: string[]): Page => ({
      groups: keys.map((k) => groups.find((g) => g.id === k)!),
      rules: { by: 'hand', keys },
    });
    const sent: GroupRules[] = [];
    const answers: (() => void)[] = [];
    vi.spyOn(later, 'groups').mockImplementation(() => new Promise(() => undefined));
    vi.spyOn(later, 'setGroupRules').mockImplementation((r) => {
      sent.push(r);
      return new Promise((done) => answers.push(() => done(page(r.keys!))));
    });
    laterData.groups().put(page(['One', 'Two', 'Three']));
    const made = mount(Groups, { target: document.body });
    close = () => (menu.close(), void unmount(made));
    await settle();
    const down = async (name: string) => {
      document.querySelector<HTMLButtonElement>(`[aria-label="Edit ${name}"]`)!.click();
      await settle();
      menu.now!.items.find((i) => i?.label === 'Move down')!.run!();
      menu.close();
      await settle();
    };
    await down('One'); // One goes under Two
    await down('Two'); // and Two back under One, before anything is answered
    for (let i = 0; i < answers.length; i++) {
      answers[i]!();
      await settle();
    }
    await down('Three');
    expect(sent.map((r) => r.keys!.join())).toEqual(['Two,One,Three', 'One,Two,Three', 'One,Two,Three']);
  });
});

describe('a locked household group that was deleted', () => {
  it('keeps its Undo beside a provider group of its name, and loses it once it is made again', async () => {
    vi.stubGlobal('fetch', () => new Promise(() => undefined));
    const theirs = { id: 'news', name: 'News', kind: 'group', count: 17 } as Group;
    const mine = { id: 'house:1', name: 'News', kind: 'house', count: 1, keys: ['c:a'], locked: true } as Group;
    let now = [theirs, mine];
    const page = (): Page => ({ groups: structuredClone(now), rules: { by: 'ours' } });
    vi.spyOn(later, 'groups').mockImplementation(async () => page());
    vi.spyOn(later, 'dropGroup').mockImplementation(async () => void (now = [theirs]));
    laterData.groups().put(page());
    const made = mount(Groups, { target: document.body });
    close = () => (menu.close(), void unmount(made));
    await settle();
    document.querySelector<HTMLButtonElement>('[aria-label="Edit News"]')!.click();
    await settle();
    menu.now!.items.find((i) => i && i.label === 'Delete this group')!.run!();
    menu.close();
    await settle();
    laterData.groups().put(page()); // read again
    await settle();
    expect(notices.items.map((n) => n.say)).toEqual(['Deleted News.']);
    laterData.groups().put({ groups: [theirs, { ...mine, id: 'house:2' }], rules: { by: 'ours' } });
    await settle();
    expect(notices.items).toEqual([]);
  });
});
