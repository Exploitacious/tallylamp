// @vitest-environment happy-dom
/** The player's "More": a line does what it said when the menu opened, or the menu says that it is no longer so. */
import { afterEach, describe, expect, it, vi } from 'vitest';
import { session } from '../lib/api/stores.svelte';
import { menu } from '../lib/ui';
import { look } from '../lib/look.svelte';
import { later } from '../lib/api/later';

const playing = vi.hoisted(() => ({
  player: {
    target: { key: 'c:a' },
    isLive: true,
    program: { s: 1, e: 2, t: 'Porch Hour' },
    session: { before: { pos: 90, updated: 0 } },
    shape: 'fit',
    sleep: { choice: 'off', set: () => undefined },
    nightPossible: true,
    nightSound: false,
    setNight: vi.fn(),
    seek: vi.fn(),
    stop: vi.fn(),
  },
}));
vi.mock('../lib/player', () => playing);
const { moreMenu, sleepMenu } = await import('./more');

afterEach(() => menu.close());
const line = (start: string) => menu.now!.items.find((i) => i?.label.startsWith(start))!;
const open = () => moreMenu(document.body, () => undefined);

describe("the player's More", () => {
  it('switches to the other of what it said, whatever was switched since', async () => {
    const hide = vi.spyOn(later, 'private').mockReturnValue(new Promise(() => undefined));
    session.boot = { screen: { private: false } } as never;
    open();
    playing.player.nightSound = true;
    session.boot = { screen: { private: true } } as never;
    line('Night mode').run!();
    line('Private viewing').run!();
    expect(playing.player.setNight).toHaveBeenCalledWith(true);
    await vi.waitFor(() => expect(hide).toHaveBeenCalledWith(true));
    playing.player.nightSound = false;
    session.boot = undefined;
  });

  it('says of its way back, and of the end of a program, once something else plays', () => {
    open();
    const back = line('Back to');
    expect(back.moved!()).toBeUndefined();
    playing.player.target = { key: 'c:b' };
    expect(back.moved!()).toBe('Something else is playing now.');
    sleepMenu(document.body);
    const end = line('When Porch Hour ends');
    expect(end.moved!()).toBeUndefined();
    expect(line('30 minutes').moved).toBeUndefined();
    playing.player.program = { s: 2, e: 3, t: 'The next one' };
    expect(end.moved!()).toBe('Something else is playing now.');
  });
});

it('has "Stop" in TV mode, where nothing else stops what plays', () => {
  look.setTv(true);
  open();
  line('Stop').run!();
  expect(playing.player.stop).toHaveBeenCalled();
  look.setTv(undefined);
  open();
  expect(line('Stop')).toBeUndefined();
});
