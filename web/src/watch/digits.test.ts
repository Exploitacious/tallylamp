import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Card } from '../lib/api';
import { Digits } from './digits.svelte';

const all: Card[] = [7, 71, 712, 12].map((n) => ({ key: `c:${n}`, kind: 'channel', title: `Channel ${n}`, number: n }));

describe('typing a channel number', () => {
  let tuned: string[];
  let d: Digits;
  let slow = 0;
  beforeEach(() => {
    vi.useFakeTimers();
    tuned = [];
    slow = 0;
    d = new Digits(
      (c) => tuned.push(c.key),
      async (n) => {
        if (slow) await new Promise((done) => setTimeout(done, slow));
        return all.filter((c) => String(c.number).startsWith(n)).sort((a, b) => a.number! - b.number!);
      },
    );
  });
  afterEach(() => void vi.useRealTimers());

  it('tunes the best match a moment after the last digit', async () => {
    d.type('7');
    await vi.advanceTimersByTimeAsync(1000);
    d.type('1');
    await vi.advanceTimersByTimeAsync(1000);
    expect(tuned).toEqual([]);
    await vi.advanceTimersByTimeAsync(500);
    expect(tuned).toEqual(['c:71']);
    expect(d.active).toBe(false);
  });
  it('takes Enter at once, also when the answer is still on its way', async () => {
    slow = 300;
    d.type('1');
    void d.take();
    expect(tuned).toEqual([]);
    await vi.advanceTimersByTimeAsync(310);
    expect(tuned).toEqual(['c:12']);
  });
  it('says so when nothing has that number, and starts over with the next digit', async () => {
    d.type('9');
    await vi.advanceTimersByTimeAsync(1450);
    expect([d.none, d.typed]).toEqual([true, '9']);
    d.type('7');
    expect([d.none, d.typed]).toEqual([false, '7']);
    d.clear();
    await vi.advanceTimersByTimeAsync(3000);
    expect(tuned).toEqual([]);
  });
  it('does not start with a zero and can be taken back', async () => {
    d.type('0');
    expect(d.active).toBe(false);
    d.type('7');
    d.type('2');
    d.erase();
    expect(d.typed).toBe('7');
    d.erase();
    expect(d.active).toBe(false);
  });
});
