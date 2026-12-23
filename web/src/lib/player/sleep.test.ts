import { beforeEach, describe, expect, it } from 'vitest';
import { Sleep } from './sleep.svelte';

describe('the sleep timer', () => {
  let said: string[];
  let loud: number;
  let s: Sleep;
  beforeEach(() => {
    said = [];
    loud = 1;
    s = new Sleep({ warn: () => said.push('warn'), fade: (p) => (loud = p), stop: () => said.push('stop') });
  });

  it('warns once a minute before, fades, stops and is off again', () => {
    s.set(15, 0);
    s.tick(undefined, 13 * 60_000);
    expect([said, loud, s.left]).toEqual([[], 1, 120]);
    s.tick(undefined, 14 * 60_000);
    s.tick(undefined, 14 * 60_000 + 1000);
    expect(said).toEqual(['warn']);
    s.tick(undefined, 14 * 60_000 + 50_000);
    expect(loud).toBeGreaterThan(0);
    expect(loud).toBeLessThan(1);
    s.tick(undefined, 15 * 60_000);
    expect(said).toEqual(['warn', 'stop']);
    expect([s.choice, loud]).toEqual(['off', 1]);
    s.tick(undefined, 16 * 60_000);
    expect(said).toHaveLength(2);
  });
  it('follows the end of what is on, also when somebody goes back', () => {
    s.set('end', 0);
    s.tick(undefined, 0); // not known yet
    s.tick(50, 0);
    s.tick(900, 0);
    s.tick(40, 0);
    expect(said).toEqual(['warn', 'warn']);
    s.tick(0, 0);
    expect(said.at(-1)).toBe('stop');
  });
  it('gives the sound back when it is turned off in the last seconds', () => {
    s.set(15, 0);
    s.tick(undefined, 15 * 60_000 - 5000);
    expect(loud).toBeLessThan(0.3);
    s.set('off', 0);
    expect(loud).toBe(1);
  });
});
