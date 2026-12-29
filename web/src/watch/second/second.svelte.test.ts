// @vitest-environment happy-dom
/** The second video: taking the whole screen, it goes once the main picture has it, and not before. */
import { flushSync, mount, tick, unmount } from 'svelte';
import { expect, it, vi } from 'vitest';
import { api } from '../../lib/api/client';
import type * as T from '../../lib/api/types';
import { player } from '../../lib/player';
import { second } from './second.svelte';
import Second from './Second.svelte';

vi.mock('../../lib/player/engine', () => ({ nativeEngine: () => ({ destroy: () => undefined, wall: () => 0 }) }));
vi.mock('../../lib/api/able', () => ({ able: async () => ({ caps: async () => ({ nativeHls: true }) }) }));

async function settle() {
  for (let i = 0; i < 4; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 0));
  }
}

it('stays while the main picture only asks for it, and goes once that one has it', async () => {
  vi.spyOn(api, 'play').mockResolvedValue({ id: 's2', key: 'm:b', mode: 'file', start: 0 } as T.Session);
  vi.spyOn(api, 'stop').mockResolvedValue(undefined);
  const play = vi.spyOn(player, 'play').mockResolvedValue(undefined);
  player.session = { id: 's1', key: 'm:a' } as T.Session;
  const card: T.Card = { key: 'm:b', kind: 'film', title: 'Small Hours' };
  second.show(card, { key: 'm:b' });
  const made = mount(Second, { target: document.body });
  await settle();
  document.querySelector<HTMLButtonElement>('[aria-label="Full screen"]')!.click();
  await settle();
  expect(play).toHaveBeenCalledWith({ key: 'm:b' }, { card });
  expect(second.want).toBeDefined(); // a question may still be closed without an answer
  player.session = { id: 's3', key: 'm:b' } as T.Session;
  await settle();
  expect(second.want).toBeUndefined();
  await unmount(made);
  player.session = undefined;
  vi.restoreAllMocks();
});
