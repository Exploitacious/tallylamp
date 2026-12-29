import { describe, expect, it } from 'vitest';
import { unused } from './words';

describe('how long an address for another app lives', () => {
  it('is 2 minutes for a channel as it is now, and 10 for what can wait', () => {
    const live = { windowStart: 0, edge: 0, catchup: 0, programs: [] };
    expect(unused({ kind: 'channel', live })).toBe(
      'Open it within 2 minutes. The URL stops working 2 minutes after the other app stops playing.',
    );
    for (const s of [{ kind: 'film' }, { kind: 'recording' }, { kind: 'catchup', live }]) {
      expect(unused(s)).toContain('within 10 minutes');
    }
    expect(unused({ kind: 'channel', live: { ...live, ends: 1 } })).toContain('within 10 minutes');
  });
});
