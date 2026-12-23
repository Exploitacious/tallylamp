import { expect, it } from 'vitest';
import { folded } from './log';

const e = (id: number, at: number, until: number, what: string, who = 'Sam', where = 'Desk') => ({
  id,
  at,
  until,
  what,
  who,
  where,
});

it('folds channels that were only passed into the one where somebody stayed', () => {
  const log = folded([
    e(6, 5000, 0, 'CNN'),
    e(5, 4970, 5000, 'ESPN'),
    e(4, 4950, 4970, 'ABC'),
    e(3, 4000, 4030, 'NBC'), // long before: that was another evening
    e(2, 3000, 4000, 'Dune', 'Mila', 'Sofa'),
    e(1, 2990, 3000, 'Fox', 'Sam', 'Desk'), // somebody else's
  ]);
  expect(log.map((l) => [l.what, l.at, l.also])).toEqual([
    ['CNN', 4950, 2],
    ['NBC', 4000, undefined],
    ['Dune', 3000, undefined],
    ['Fox', 2990, undefined],
  ]);
});
