// @vitest-environment happy-dom
/** A group moved twice before the server has answered the first move. */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterAll, afterEach, describe, expect, it, vi } from 'vitest';
import { clearCache } from '../../../lib/api/cache.svelte';
import { later, laterData } from '../../../lib/api/later';
import { ApiError, notices, type Group, type GroupRules, type Groups as Page } from '../../../lib/api';
import { menu } from '../../../lib/ui';
import Groups from './Groups.svelte';

let close: () => void = () => undefined;
afterEach(async () => {
  close();
  await settle(); // the page lets go of what it read, and the next one asks anew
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
    await down('Three'); // at the end already: nothing to write
    await down('One'); // counted from the order the answers left
    expect(sent.map((r) => r.keys!.join())).toEqual(['Two,One,Three', 'One,Two,Three', 'Two,One,Three']);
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

describe('the rules for the provider’s group names', () => {
  const rules = { by: 'name', clean: false, strip: ['ADL', 'APL'] };
  const main = () => document.body.textContent!;
  const press = async (name: string) => {
    [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === name)!.click();
    await settle();
  };
  it('are not offered before they have been read, and only what was changed is sent', async () => {
    let fail = true;
    vi.spyOn(later, 'groups').mockImplementation(async () => {
      if (fail) throw new ApiError(503, 'http_503', 'Try again in a moment.');
      return { groups: [], rules };
    });
    const preview = vi.spyOn(later, 'previewGroups').mockResolvedValue([]);
    const set = vi.spyOn(later, 'setGroupRules').mockResolvedValue({ groups: [], rules: { ...rules, clean: true } });
    const made = mount(Groups, { target: document.body });
    close = () => void unmount(made);
    await settle();
    expect(main()).toContain("Couldn't load the groups");
    // No switch, field or order of the form's own: each would read as the household's, and could be written back.
    expect(document.querySelector('input, [role=switch]'), main()).toBeNull();
    expect(main()).not.toContain('Default order');
    fail = false;
    await press('Try again');
    expect(main()).toContain('Alphabetical');
    document.querySelector<HTMLElement>('[role=switch]')!.click();
    await new Promise((done) => setTimeout(done, 300)); // the preview waits for the typing to end
    await settle();
    await press('Apply names');
    expect(preview.mock.calls).toEqual([[{ clean: true }]]);
    expect(set.mock.calls).toEqual([[{ clean: true }]]);
  });
});

describe("the preview of the provider's names", () => {
  const sports = { id: 'group:a', name: 'Sports', kind: 'group', count: 1 } as Group;
  const named = { id: 'group:b', name: 'Films', kind: 'group', count: 1, named: true } as Group;
  const raw = [
    { id: 'group:a', was: 'CA | SPORTS', name: 'CA | SPORTS' },
    { id: 'group:b', was: 'CA | FILMS', name: 'CA | FILMS' },
  ];
  const debounced = async () => {
    await new Promise((done) => setTimeout(done, 300));
    await settle();
  };
  const button = (words: string) =>
    [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === words)!;
  async function off() {
    vi.spyOn(later, 'groups').mockImplementation(() => new Promise(() => undefined));
    laterData.groups().put({ groups: [sports, named], rules: { clean: true } });
    const made = mount(Groups, { target: document.body });
    close = () => void unmount(made);
    await settle();
    document.querySelector<HTMLElement>('[role=switch]')!.click();
    await settle();
  }

  it('lists what would read otherwise than now', async () => {
    vi.spyOn(later, 'previewGroups').mockResolvedValue(raw);
    await off();
    await debounced();
    const lines = [...document.querySelectorAll('.preview p')].map((p) => p.textContent);
    expect(lines).toEqual(['Sports CA | SPORTS']);
  });

  it('goes with its choice, and says why the next one did not come', async () => {
    const asked = vi.spyOn(later, 'previewGroups').mockResolvedValue(raw);
    await off();
    await debounced();
    asked.mockRejectedValue(new ApiError(503, 'starting', 'The server is starting.'));
    const prefixes = document.querySelector<HTMLInputElement>('input[aria-describedby]')!;
    prefixes.value = 'CA';
    prefixes.dispatchEvent(new Event('input', { bubbles: true }));
    await settle();
    expect(document.querySelector('.preview')).toBeNull();
    expect(document.querySelector('span[aria-hidden=true].text'), 'it shows that it loads').not.toBeNull();
    expect(button('Apply names').disabled).toBe(true);
    await debounced();
    expect(document.body.textContent).toContain('The server is starting.');
    expect(button('Apply names').disabled).toBe(true);
    asked.mockResolvedValue(raw);
    button('Try again').click();
    await debounced();
    expect(button('Apply names').disabled).toBe(false);
    // Typed back to the prefixes there are: only the switch is another choice now.
    prefixes.value = '';
    prefixes.dispatchEvent(new Event('input', { bubbles: true }));
    laterData.groups().put({ groups: [sports, named], rules: { clean: true, strip: ['UK'] } });
    await settle();
    expect(prefixes.value).toBe('UK');
  });
});
