/**
 * Which subtitles are on at a moment. The browser parses them and we draw them, because only then can they have a person's size and
 * background, wait a little when they come too early, and move up when the controls are there.
 */
export interface Line {
  /** Drawn at the top: signs, songs, and captions that make room for something below. */
  top: boolean;
  cue: VTTCue;
}

/** Cues are in the order they start. Nothing that is still on started more than this many cues ago. */
const LOOK_BACK = 24;

export function cuesAt(track: TextTrack | undefined, t: number): Line[] {
  const list = track?.cues;
  if (!list?.length) return [];
  let a = 0;
  let b = list.length;
  while (a < b) {
    const m = (a + b) >> 1;
    if (list[m]!.startTime <= t) a = m + 1;
    else b = m;
  }
  const out: Line[] = [];
  for (let i = Math.max(0, a - LOOK_BACK); i < a; i++) {
    const c = list[i] as VTTCue;
    if (c.endTime > t && c.text.trim()) out.push({ top: high(c), cue: c });
  }
  // Captions of live television come as one cue for each row of the screen, the lowest first.
  return out.sort((x, y) => row(x.cue) - row(y.cue));
}

const row = (c: VTTCue) => (typeof c.line === 'number' ? c.line : 99);
/** Rows are counted from 0 or in percent of the height; "auto" is the bottom. */
function high(c: VTTCue): boolean {
  if (typeof c.line !== 'number' || c.line < 0) return false;
  return c.snapToLines ? c.line < 8 : c.line < 45;
}

/** Two lists that would be drawn the same. */
export const sameLines = (a: Line[], b: Line[]): boolean =>
  a.length === b.length && a.every((x, i) => x.cue === b[i]!.cue);
