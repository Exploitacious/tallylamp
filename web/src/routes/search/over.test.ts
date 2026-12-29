import { describe, expect, it } from 'vitest';
import type { Card } from '../../lib/api';
import { when } from '../../lib/format/time';
import { over, overLine } from './over';

const at = (s: string) => Math.floor(new Date(s).getTime() / 1000);
const now = at('2026-12-22T20:10:00');
const program = (from: string, to: string) =>
  ({ key: 'c', kind: 'program', title: 'The Six', sub: 'Signal 24', starts: at(from), ends: at(to) }) as Card;

describe('what has been on, in the search', () => {
  it('says that a program is over, and not that it started', () => {
    expect(overLine(program('2026-12-22T17:17:00', '2026-12-22T18:17:00'), now)).toBe(
      'Signal 24, ended 1 hour 53 minutes ago',
    );
    const last = program('2026-12-21T20:30:00', '2026-12-21T21:00:00');
    // Alone it begins with a capital, behind the name of a channel it goes on.
    expect(over(last, now)).toBe(when(last.starts!, now));
    expect(over(last, now)).toMatch(/^Yesterday /);
    expect(overLine(last, now)).toMatch(/^Signal 24, yesterday /);
    expect(over(program('2026-12-22T17:17:00', '2026-12-22T18:17:00'), now)).toBe('Ended 1 hour 53 minutes ago');
  });
  it('leaves what is on and what is to come to the row', () => {
    expect(overLine(program('2026-12-22T19:40:00', '2026-12-22T20:40:00'), now)).toBeUndefined();
    expect(overLine(program('2026-12-22T21:00:00', '2026-12-22T22:00:00'), now)).toBeUndefined();
  });
});
