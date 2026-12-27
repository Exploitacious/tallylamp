import { describe, expect, it } from 'vitest';
import { toldApart } from './words';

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
