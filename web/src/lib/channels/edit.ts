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

/** Does something to channels and says what else came of it, such as to the one that had the number. True when it was done. */
export async function doing(work: () => Promise<ChannelsChanged>, say?: string): Promise<boolean> {
  try {
    const r = await work();
    channelsChanged();
    const words = [say, r.say].filter(Boolean).join(' ');
    if (words) notices.say(words, { kind: 'good', stay: r.say ? 9000 : 4500 });
    return true;
  } catch (err) {
    notices.fail(err);
    return false;
  }
}
export const change = (key: string, c: ChannelChange, say?: string) => doing(() => later.changeChannel(key, c), say);
export const changeMany = (c: ChannelsChange, say?: string) => doing(() => later.changeChannels(c), say);
export const restore = (key: string, name: string) =>
  doing(() => later.restoreChannel(key), `${name} is back to the provider's settings.`);
