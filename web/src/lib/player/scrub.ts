import type { Program } from '../api/model';

/**
 * The arithmetic of moving through something that plays: a bar under a finger, a key that is held, the pieces a bar is drawn from.
 * Times are seconds, or unix seconds for live; nothing here cares which.
 */
export interface Span {
  from: number;
  to: number;
}
const clip = (v: number, a: number, b: number) => Math.min(b, Math.max(a, v));

/** Where a moment is on the bar, 0 to 1. */
export const partOf = (s: Span, t: number): number => (s.to > s.from ? clip((t - s.from) / (s.to - s.from), 0, 1) : 0);
/** The moment at a place on the bar. */
export const momentAt = (s: Span, part: number): number => s.from + clip(part, 0, 1) * (s.to - s.from);

/** Pulling away from the bar makes the same movement count for less, so a two hour film can be set to the second with a thumb. */
export const FINE = [
  { away: 200, rate: 0.05, say: 'Second by second' },
  { away: 120, rate: 0.2, say: 'Slow' },
  { away: 56, rate: 0.5, say: 'Half speed' },
] as const;
export const fineness = (away: number): { rate: number; say: string } =>
  FINE.find((f) => away >= f.away) ?? { rate: 1, say: '' };

/** A finger on the bar. It lands where it touches; after that only its movement counts, at the rate its distance gives. */
export class Drag {
  at: number;
  say = '';
  #x: number;
  readonly #width: number;
  #bent = false;

  constructor(s: Span, width: number, x: number) {
    this.#width = Math.max(1, width);
    this.#x = x;
    this.at = momentAt(s, x / this.#width);
  }
  /** `away` is how far above or below the bar the finger is. */
  move(s: Span, x: number, away: number): number {
    const { rate, say } = fineness(away);
    this.say = say;
    if (rate < 1) this.#bent = true;
    // Never pulled away: exactly under the finger, also after running past an end.
    if (!this.#bent) this.at = momentAt(s, x / this.#width);
    else this.at = clip(this.at + ((x - this.#x) / this.#width) * (s.to - s.from) * rate, s.from, s.to);
    this.#x = x;
    return this.at;
  }
}

/** A key that is held goes faster the longer it is held: 5, 15, 30, then 60 seconds a step, about eight steps a second. */
export class Hold {
  #since = 0;
  #last = -Infinity;
  #by = 0;

  /** Seconds to move for this press; 0 when it comes too soon after the last one. */
  step(base: number, repeat: boolean, now: number): number {
    if (!repeat || base !== this.#by) {
      this.#since = now;
      this.#last = now;
      this.#by = base;
      return base;
    }
    if (now - this.#last < 120) return 0;
    this.#last = now;
    const held = now - this.#since;
    return base * (held < 1200 ? 1 : held < 3000 ? 3 : held < 6000 ? 6 : 12);
  }
}

export interface Piece extends Span {
  title: string;
  /** Can be played: on the disk of the house. */
  here: boolean;
}

/** A stretch of live television cut where one program ends and the next begins. What the guide does not know has no title. */
export function programPieces(s: Span, programs: readonly Program[]): Piece[] {
  const out: Piece[] = [];
  let at = s.from;
  const add = (to: number, title: string) => {
    if (to - at >= 1) out.push({ from: at, to, title, here: true });
    at = Math.max(at, to);
  };
  for (const p of [...programs].sort((a, b) => a.s - b.s)) {
    if (p.e <= at || p.s >= s.to) continue;
    if (p.s > at) add(p.s, '');
    add(Math.min(p.e, s.to), p.t);
  }
  add(s.to, '');
  return out;
}

/** A film cut at its chapters. Chapters that start in the same second, or past the end, are left out. */
export function chapterPieces(seconds: number, chapters: readonly { start: number; name: string }[]): Piece[] {
  const marks = [...chapters].sort((a, b) => a.start - b.start).filter((c) => c.start < seconds - 1);
  const out: Piece[] = [];
  marks.forEach((c, i) => {
    const from = i === 0 ? 0 : c.start;
    const to = marks[i + 1]?.start ?? seconds;
    if (to - from >= 1) out.push({ from, to, title: c.name, here: true });
  });
  return out.length > 1 ? out : [{ from: 0, to: seconds, title: '', here: true }];
}

/** What can be skipped at a moment: an intro, a recap, or credits, as the file names them. */
export function skippable(
  at: number,
  seconds: number,
  chapters: readonly { start: number; name: string }[] | undefined,
): { to: number; label: string } | undefined {
  const list = chapters ?? [];
  let i = list.length - 1;
  while (i >= 0 && list[i]!.start > at + 0.5) i--;
  const c = list[i];
  if (!c) return undefined;
  const to = list[i + 1]?.start ?? seconds;
  if (to - at < 3) return undefined;
  const label = /recap|previously/i.test(c.name)
    ? 'Skip recap'
    : /\b(?:intro|opening|main titles?|title sequence)\b/i.test(c.name) && to - c.start < 240
      ? 'Skip intro'
      : undefined;
  return label && { to, label };
}

/** The same stretches in order, with the ones that overlap or are no further apart than `slack` made one. */
export function joined(a: readonly (readonly [number, number])[], slack = 0.01): [number, number][] {
  const out: [number, number][] = [];
  for (const [x, y] of [...a].sort((p, q) => p[0] - q[0])) {
    const last = out[out.length - 1];
    if (last && x <= last[1] + slack) last[1] = Math.max(last[1], y);
    else out.push([x, y]);
  }
  return out;
}

/** Everything in `a` that is also between `from` and `to`. */
export const within = (a: readonly (readonly [number, number])[], s: Span): [number, number][] =>
  a.map(([x, y]): [number, number] => [Math.max(x, s.from), Math.min(y, s.to)]).filter(([x, y]) => y > x);
