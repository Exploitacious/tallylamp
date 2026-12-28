import { tick } from 'svelte';
import { invalidate, marks, notices, resource, type Card, type Taste, type TasteChoice, type Undoable } from '../api';
import { del, get, put, type CallOptions } from '../api/client';
import { inTurn, remove, takeBack } from '../api/turns';
import { STALE } from '../api/stores.svelte';
import { recover } from '../focus';

/**
 * What somebody says about a film or a show: "more", "less", or nothing to take it back. It is asked for now and then, so it
 * loads when it is. What was said is read back through `marks.taste`.
 */
type Said = Pick<Card, 'key' | 'title' | 'taste'>;

/** The routes about taste live here, not with the others in `api`: nothing on the first screen asks them. */
const ask = (o?: CallOptions) => get<Taste>('taste', undefined, o);
const tell = (key: string, verdict: string, o?: CallOptions) => {
  const path = `taste/${encodeURIComponent(key)}`;
  return verdict ? put<void>(path, { verdict } satisfies TasteChoice, o) : del<void>(path, o);
};
/** Takes a verdict back, and says how to give it back as it was. */
const forget = (key: string) => del<Undoable>(`taste/${encodeURIComponent(key)}?undo=1`);

/** What the picks go by, as `data` has other answers. */
export const tasteData = () => resource('taste', ask, { keep: 'later', fresh: 60_000 });

/**
 * "Not for me" takes it off the shelves, so like everything that takes something away it is told to the server only when Undo
 * has passed. Said of an episode, it is said of its show.
 */
export function setTaste(c: Said, verdict: string, quiet = false): Promise<boolean> {
  const key = c.key.split('/')[0]!;
  const id = `taste/${key}`;
  const before = marks.taste(c);
  marks.keep(id); // what was still waiting to be sent no longer counts
  if (verdict === 'less') {
    remove({
      id,
      say: `${c.title} won't be recommended.`,
      send: (o) => inTurn(id, () => tell(key, verdict, o)),
      stale: STALE['taste']!,
    });
    // The card left its row: the ring goes to the one that moved up to its place.
    void tick().then(recover);
    return Promise.resolve(true); // told later, when Undo has passed
  }
  let press = '';
  const send = async () => (verdict ? await tell(key, verdict) : (await forget(key)).undo);
  return marks
    .set('taste', key, verdict, send, STALE['taste']!, (id) => (press = id as string))
    .then((ok) => {
      if (ok === false) return false;
      if (!ok || quiet) return true;
      const undo = verdict
        ? () => setTaste(c, before, true)
        : () => void takeBack(press, [{ mark: 'taste', key }], STALE['taste']!);
      notices.say(verdict ? `You'll see more like ${c.title}.` : `Removed your rating for ${c.title}.`, {
        kind: verdict ? 'good' : 'info',
        action: { label: 'Undo', run: undo },
      });
      return true;
    });
}

/** Every verdict at once. */
export async function startOver(said: Taste): Promise<boolean> {
  try {
    await inTurn('taste', () => del<void>('taste'));
  } catch (err) {
    notices.fail(err);
    return false;
  }
  for (const c of [...said.more, ...said.less]) {
    marks.keep(`taste/${c.key}`);
    // Sent already: this only says it here, over what the answers on screen still say.
    void marks.set('taste', c.key, '', () => Promise.resolve(), []);
  }
  invalidate(...STALE['taste']!);
  return true;
}
