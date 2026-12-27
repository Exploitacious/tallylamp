import { describe, expect, it } from 'vitest';
import { when, within } from '../../lib/format/time';
import { onAt } from './onat';

const at = (s: string) => Math.floor(new Date(s).getTime() / 1000);
const now = at('2026-12-22T20:10:00');

describe('when a saved program is on', () => {
  it('is on at a time today, and on a day later', () => {
    expect(onAt(at('2026-12-22T21:00:00'), now)).toBe('On at 9:00 PM');
    expect(onAt(at('2026-12-23T18:00:00'), now)).toBe(`On ${within(when(at('2026-12-23T18:00:00'), now))}`);
  });
});
