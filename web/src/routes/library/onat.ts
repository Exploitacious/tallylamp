import { atClock } from '../../lib/format/before';
import { when } from '../../lib/format/time';
/** When something that is to come is on: "On at 6:00 PM", "On tomorrow at 8:00 PM". */
export const onAt = (start: number, now: number, h24 = false): string => `On ${atClock(when(start, now, h24))}`;
