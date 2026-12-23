import type { LineEntry } from '../../lib/api';

export interface Line extends LineEntry {
  /** So many others by the same person were on for less than a minute right before it: somebody looked for something. */
  also?: number;
}

const PASSING = 60;

/** The log with the channels somebody only passed folded into the one where they stayed. Newest first, as it comes. */
export function folded(entries: readonly LineEntry[]): Line[] {
  const out: Line[] = [];
  for (const e of entries) {
    const last = out.at(-1);
    const passed = !!e.until && e.until - e.at < PASSING;
    if (last && passed && last.who === e.who && last.where === e.where && last.at - e.until! < PASSING) {
      last.also = (last.also ?? 0) + 1;
      last.at = e.at; // where the looking began
    } else out.push({ ...e });
  }
  return out;
}
