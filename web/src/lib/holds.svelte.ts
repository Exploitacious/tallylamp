import { notices } from './api';

/**
 * A sentence with its Undo stands only while what it speaks of is as it says. Another tab, device or person is heard of by
 * what this one reads again; the echo of one's own press reads the same, and leaves it be.
 */

/** Asked again whenever what `still` reads changes; `gone` once, when it is no longer so. */
export function holds(still: () => boolean, gone: () => void): void {
  let over = false;
  const off = $effect.root(() => {
    $effect(() => {
      if (over || still()) return;
      over = true;
      // Once this look is done: what goes then may be what was just read.
      queueMicrotask(() => {
        off();
        gone();
      });
    });
  });
}

/** `still`: false once it is not so any more, undefined while nobody can tell. */
export function standsWhile(note: number, still: () => boolean | undefined): void {
  holds(
    () => notices.items.some((n) => n.id === note) && still() !== false,
    () => notices.close(note),
  );
}

/** For what is read a while after the press: it has to have been seen so once before "not so" counts. */
export function onceSo(still: () => boolean | undefined): () => boolean | undefined {
  let seen = false;
  return () => {
    const now = still();
    seen ||= now === true;
    return seen ? now : undefined;
  };
}

/** What a list says, only when it is the server's word of now: an answer from before may not have it yet. */
export const read = <T, R>(list: { confirmed: boolean; data: T | undefined }, look: (now: T) => R): R | undefined => {
  const { data } = list;
  return list.confirmed && data !== undefined ? look(data) : undefined;
};

/** The same of a list a removal was pressed on: one that was never read here is not fetched for a removal that waits. */
export const readHere = <T, R>(
  list: { confirmed: boolean; data: T | undefined; peek(): T | undefined },
  look: (now: T) => R,
): R | undefined => (list.peek() === undefined ? undefined : read(list, look));
