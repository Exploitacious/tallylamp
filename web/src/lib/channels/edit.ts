import { notices, resync } from '../api';
import { later, laterData } from '../api/later';
import type { ChannelChange, ChannelsChange, ChannelsChanged, Group, GroupChange } from '../api/types';
import { read, standsWhile } from '../holds.svelte';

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
 * done, else true. A sentence about a change that the server can give back has Undo: each channel gets what it had, and one
 * that was changed again since is left as it is. The sentence and its Undo go once somebody has been at the channels again.
 */
export async function doing(work: () => Promise<ChannelsChanged>, say?: string): Promise<boolean> {
  try {
    const r = await work();
    channelsChanged();
    const words = [say, r.say].filter(Boolean).join(' ');
    const press = say && r.undo;
    const action = press ? { label: 'Undo', run: () => void doing(() => later.undoChannels(press)) } : undefined;
    const note =
      words &&
      notices.say(words, {
        kind: 'good',
        stay: r.say ? 9000 : action ? 8000 : 4500,
        action,
        // By this name another device's change to hidden channels, favorites or lists takes it away (turns.ts).
        about: press ? [`channels/${press}`] : undefined,
      });
    if (note && press) untilEdited(note);
    return true;
  } catch (err) {
    notices.fail(err);
    return false;
  }
}
/** The sentence stands while the household's edits read as right after the press: a later one, from anywhere, shows there. */
function untilEdited(note: number): void {
  let had: string | undefined;
  standsWhile(note, () =>
    read(laterData.channelEdits(), (now) => {
      const is = JSON.stringify(now.channels.map((c) => [c.card.key, c.edit]));
      return is === (had ??= is);
    }),
  );
}
export const change = (key: string, c: ChannelChange, say?: string): Promise<boolean> =>
  doing(() => later.changeChannel(key, c), say);
export const changeMany = (c: ChannelsChange, say?: string): Promise<boolean> =>
  doing(() => later.changeChannels(c), say);
export const restore = (key: string, name: string, say = `${name} is back to the provider's settings.`) =>
  doing(() => later.restoreChannel(key), say);
