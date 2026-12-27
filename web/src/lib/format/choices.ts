/** What some settings can be chosen from. One module, so that neither is a file of its own for the first script to name. */
import { many } from './words';

/**
 * The times "Still watching?" can be asked after, as choices: "Never", 15 and 30 minutes, "After 1 hour" to "After 8 hours". A
 * value below zero is minutes: the wire has its own field for them (stillMinutes).
 */
export const stillChoices = [0, -15, -30, 1, 2, 3, 4, 5, 6, 7, 8].map((h) => ({
  value: String(h),
  label: h === 0 ? 'Never' : h < 0 ? `After ${-h} minutes` : `After ${h === 1 ? '1 hour' : `${h} hours`}`,
}));

const DAYS = [7, 14, 30, 90, 180, 365];

/**
 * How long a single recording is kept: the choice of the house, or of one recording (`own`), where 0 is what the house
 * does and -1 is for good. What is set and not in the list is in it all the same.
 */
export function keepFor(now: number, own = false): { value: number; label: string }[] {
  const days = now > 0 && !DAYS.includes(now) ? [...DAYS, now].sort((a, b) => a - b) : DAYS;
  return [
    ...(own
      ? [
          { value: 0, label: 'As the house does' },
          { value: -1, label: 'Never' },
        ]
      : [{ value: 0, label: 'Never' }]),
    ...days.map((d) => ({ value: d, label: `After ${many(d, 'day')}` })),
  ];
}
export const keepSaid = (now: number) => keepFor(now, true).find((o) => o.value === now)?.label;
