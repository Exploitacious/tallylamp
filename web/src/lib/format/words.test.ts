import { describe, expect, it } from 'vitest';
import type { Card } from '../api/types';
import { toldApart } from '../../routes/library/places';
import { calledOf, size, subOf } from './words';

describe('episodes of one show on a wall', () => {
  const episode = (n: number, sub?: string): { kind: string; key: string; sub: string | undefined; why?: string } => ({
    kind: 'episode',
    key: `s:orchard/1/${n}`,
    sub,
  });
  it('are told apart by the line under each', () => {
    expect([episode(1, 'Pilot'), episode(2, 'The Dinner'), episode(3)].map((c) => toldApart(c).why)).toEqual([
      'S1 E1, Pilot',
      'S1 E2, The Dinner',
      'S1 E3',
    ]);
  });
  it('leaves a pick its reason, and everything else alone', () => {
    expect(toldApart({ kind: 'episode', key: 's:orchard/1/1', why: 'Like Survivor' }).why).toBe('Like Survivor');
    expect(toldApart({ kind: 'film', key: 'm:dune', sub: 'x' })).toEqual({ kind: 'film', key: 'm:dune', sub: 'x' });
  });
});

describe('how much room something takes', () => {
  it('is none when nothing is there, and a megabyte for the little that is', () => {
    expect([0, 20_000, 16_400_000, 2.5e9, 248e9].map(size)).toEqual(['0 MB', '1 MB', '16 MB', '2.5 GB', '248 GB']);
  });
});

describe('a recording that goes by its channel', () => {
  const now = new Date(2026, 0, 2, 20).getTime() / 1000;
  const card = (more: Partial<Card>): Card => ({
    key: 'r:1',
    kind: 'recording',
    title: 'Marigold',
    sub: 'Marigold',
    starts: now - 3600,
    ...more,
  });
  it('says its hour where the channel would be said twice, and in a sentence', () => {
    expect([subOf(card({}), now, false), calledOf(card({}), false)]).toEqual(['7:00 PM', 'Marigold at 7:00 PM']);
    expect(subOf(card({ starts: now - 86_400 }), now, true)).toBe('Yesterday 20:00');
    // A name of its own stands as it is, also one that was given a time before.
    const named = card({ title: 'Marigold, 7:00 PM' });
    expect([subOf(named, now, false), calledOf(named, false)]).toEqual(['Marigold', 'Marigold, 7:00 PM']);
  });
});
