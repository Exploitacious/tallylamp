import { describe, expect, it } from 'vitest';
import type { Card } from '../api/types';
import { onNow, outrun } from './onair';

const on = { title: 'Quiz Night', start: 1000, stop: 2800, next: 'Late News' };

describe('onNow', () => {
  it('is the program until the second it ends', () => {
    expect(onNow(on, 2799)?.title).toBe('Quiz Night');
    expect(onNow(on, 2800)).toEqual({ title: 'Late News', start: 2800, stop: 0 });
  });
  it('stops guessing when nobody has said more for a while', () => {
    expect(onNow(on, 2800 + 1799)?.title).toBe('Late News');
    expect(onNow(on, 2800 + 1800)).toBeUndefined();
    expect(onNow({ title: 'Quiz Night', start: 1000, stop: 2800 }, 2800)).toBeUndefined();
    expect(onNow(undefined, 1)).toBeUndefined();
  });
});

it('asks again only for programs that ended while somebody looked', () => {
  const card = { key: 'c:us:beacon', kind: 'channel', title: 'Beacon', on } as Card;
  expect(outrun([card], 2799)).toBe(false);
  expect(outrun([card], 2800)).toBe(true);
  expect(outrun([card], 2800 + 7 * 3600)).toBe(false);
  expect(outrun([{ ...card, kind: 'recording' }], 2800)).toBe(false);
});
