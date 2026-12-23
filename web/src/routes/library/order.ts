/** Putting things in the order a person wants. Every function returns a new list and leaves the old one alone. */

/** One thing to another place; places beyond the ends are the ends. */
export function moveTo<T>(list: readonly T[], from: number, to: number): T[] {
  const out = [...list];
  const [it] = out.splice(from, 1);
  if (it === undefined) return out;
  out.splice(Math.max(0, Math.min(out.length, to)), 0, it);
  return out;
}

/** The chosen ones first, in the order they already had. */
export function toTop<T>(list: readonly T[], chosen: ReadonlySet<T>): T[] {
  return [...list.filter((x) => chosen.has(x)), ...list.filter((x) => !chosen.has(x))];
}

/**
 * A list can hold channels that are not on screen: hidden ones, or ones the provider has taken away for a while. They keep their
 * places when the others are moved around them, so putting a list in order never loses anything.
 */
export function around(all: readonly string[], seen: readonly string[]): string[] {
  const moved = new Set(seen);
  const next = seen[Symbol.iterator]();
  const out = all.map((k) => (moved.has(k) ? next.next().value! : k));
  return [...out, ...next];
}

/** Everything between two rows, for a press with Shift. */
export function between<T>(list: readonly T[], a: T, b: T): T[] {
  const [i, j] = [list.indexOf(a), list.indexOf(b)];
  if (i < 0 || j < 0) return [b];
  return list.slice(Math.min(i, j), Math.max(i, j) + 1);
}
