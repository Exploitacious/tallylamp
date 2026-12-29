import { mount, tick, unmount } from 'svelte';
import { afterAll, afterEach, describe, expect, it } from 'vitest';
import { router } from '../../router';
import MenuHost from './MenuHost.svelte';
import { menu, type MenuItems } from './menu.svelte';

const items = (label: string): MenuItems => [{ label, run: () => undefined }];
/** Items that are still on their way, until they are given. */
function coming() {
  let give!: (v: MenuItems) => void;
  const items = new Promise<MenuItems>((done) => (give = done));
  return { items, give };
}
const shown = () => menu.now?.items.map((i) => i?.label);
const at = { x: 1, y: 1 };

afterEach(() => menu.close());
// A closed menu gives up its history entry a moment later: not after the test's page is gone.
afterAll(() => new Promise((done) => setTimeout(done, 100)));

describe('a menu whose items are still on their way', () => {
  it('says at the press that it opens, so the press is taken, and opens when they come', async () => {
    const first = coming();
    expect(menu.open(first.items, { at, title: 'Beacon' })).toBe(true);
    expect(menu.now).toBeNull();
    first.give(items('Watch'));
    await first.items;
    expect(shown()).toEqual(['Watch']);
    expect(menu.now?.title).toBe('Beacon');
  });

  it('gives way to one that was asked for after it, however late it comes', async () => {
    const slow = coming();
    menu.open(slow.items, { at });
    menu.open(items('Newer'), { at });
    slow.give(items('Older'));
    await slow.items;
    expect(shown()).toEqual(['Newer']);
  });

  it('does not open over another page than the one it was asked on', async () => {
    const was = router.entryId;
    const slow = coming();
    menu.open(slow.items, { at });
    router.entryId = 'another';
    slow.give(items('Watch'));
    await slow.items;
    expect(menu.now).toBeNull();
    router.entryId = was;
  });
});

describe('a line between groups', () => {
  it('is not drawn above the first item or under the last, where a group came out empty', () => {
    const [a, b] = ['Watch', 'Delete'].map((label) => ({ label, run: () => undefined }));
    menu.open([false, null, a, null, b, null, undefined], { at });
    expect(shown()).toEqual(['Watch', undefined, 'Delete']);
  });
});

describe('a row with nothing to run', () => {
  it('is drawn as words and not as something to press, and pressing it does nothing', async () => {
    const target = document.body.appendChild(document.createElement('div'));
    const host = mount(MenuHost, { target });
    menu.open([{ label: 'Somebody' }, { label: 'Watch', run: () => undefined }], { at });
    await tick();
    const rows = [...target.querySelectorAll<HTMLElement>('[role=menuitem]')];
    expect(rows.map((r) => [r.tagName, r.getAttribute('aria-disabled')])).toEqual([
      ['DIV', 'true'],
      ['BUTTON', null],
    ]);
    rows[0]!.click();
    expect(menu.now).not.toBeNull();
    menu.choose(menu.now!.items[0]!);
    expect(menu.now).not.toBeNull();
    await unmount(host);
    target.remove();
  });
});
