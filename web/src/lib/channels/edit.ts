import { notices, resync } from '../api';
import { later } from '../api/later';
import type { ChannelChange, ChannelsChange, ChannelsChanged, Group, GroupChange } from '../api/types';

/**
 * A channel has another name, or is locked, or open: nearly every answer shows channels or what is on them, so all of them are old, here
 * as on the other screens (`wire`) and after a PIN. A list of those it concerns would miss the next one.
 */
export const channelsChanged = resync;

/** A group of the house that was deleted, for making it again: as it was, its lock too. */
export const again = (g: Group): GroupChange => ({
  name: g.name,
  keys: g.keys ?? [],
  ...(g.locked ? { locked: true } : {}),
});

/**
 * Does something to channels and says what else came of it, such as to the one that had the number. False when it was not
 * done, else the sentence's notice, 0 where there was nothing to say. A sentence about a change that the server can give
 * back has Undo: each channel gets what it had, and one that was changed again since is left as it is.
 */
export async function doing(work: () => Promise<ChannelsChanged>, say?: string): Promise<number | false> {
  try {
    const r = await work();
    channelsChanged();
    const words = [say, r.say].filter(Boolean).join(' ');
    const press = say && r.undo;
    const action = press ? { label: 'Undo', run: () => void doing(() => later.undoChannels(press)) } : undefined;
    return words ? notices.say(words, { kind: 'good', stay: r.say ? 9000 : action ? 8000 : 4500, action }) : 0;
  } catch (err) {
    notices.fail(err);
    return false;
  }
}
export const change = async (key: string, c: ChannelChange, say?: string): Promise<boolean> =>
  (await doing(() => later.changeChannel(key, c), say)) !== false;
export const changeMany = async (c: ChannelsChange, say?: string): Promise<boolean> =>
  (await doing(() => later.changeChannels(c), say)) !== false;
export const restore = (key: string, name: string, say = `${name} is back to the provider's settings.`) =>
  doing(() => later.restoreChannel(key), say);
