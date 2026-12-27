import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { again } from './again';

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe('a piece of the app that did not come', () => {
  it('is asked for once more, and that is the answer', async () => {
    const load = vi.fn().mockRejectedValueOnce(new Error('the network changed')).mockResolvedValue('came');
    const got = again(load);
    await vi.advanceTimersByTimeAsync(1000);
    await expect(got).resolves.toBe('came');
    expect(load).toHaveBeenCalledTimes(2);
  });

  it('is given up after the second time, with what was wrong', async () => {
    const load = vi.fn().mockRejectedValue(new Error('not there'));
    const got = expect(again(load)).rejects.toThrow('not there');
    await vi.advanceTimersByTimeAsync(5000);
    await got;
    expect(load).toHaveBeenCalledTimes(2);
  });
});
