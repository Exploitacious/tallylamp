import { invalidate, notices } from '../api';
import { later } from '../api/later';
import type { ChannelChange, ChannelsChange, ChannelsChanged } from '../api/types';

/** Everything that shows a channel. */
export const channelsChanged = () =>
  invalidate('guide', 'scopes', 'channel', 'home', 'library', 'search', 'groups', 'lists', 'recordings');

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
  doing(() => later.restoreChannel(key), `${name} is as the provider has it again.`);
