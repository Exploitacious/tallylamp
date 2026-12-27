import { midway, when } from '../../lib/format/time';

/** When something that is to come is on: "On at 6:00 PM", "On tomorrow 8:00 PM". */
export function onAt(start: number, now: number, h24 = false): string {
  const w = midway(when(start, now, h24));
  return /^\d/.test(w) ? `On at ${w}` : `On ${w}`;
}
