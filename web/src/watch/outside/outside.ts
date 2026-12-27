import { mount, unmount } from 'svelte';
import { api, ApiError, ConflictError, notices } from '../../lib/api';
import { able } from '../../lib/api/able';
import { player } from '../../lib/player';
import Outside from './Outside.svelte';
import { unused } from './words';

/**
 * Hands what plays to another app: the player here lets go first, then the house is asked for an address that the other app can
 * open (docs/API.md, "Another app plays it"). The sheet lies over whatever page is left.
 */
export async function open(): Promise<void> {
  const target = player.here();
  const title = player.card?.title ?? '';
  if (!target) return;
  try {
    const caps = await (await able()).caps();
    await player.stop();
    const s = await api.play({ target, caps, quality: 'auto', external: true });
    const app = mount(Outside, {
      target: document.body,
      props: { url: s.url, title, note: unused(s), done: () => setTimeout(() => void unmount(app), 400) },
    });
  } catch (err) {
    if (err instanceof ConflictError) notices.say(err.conflict.title, { kind: 'warn' });
    else if (err instanceof ApiError) notices.fail(err);
    else throw err;
  }
}
