import { expect, it } from 'vitest';
import { qr } from './qr';

// Drawn by qrencode 4.1 (-8 -l M), an implementation that is not ours. "#" is dark.
const TALLYLAMP = `
#######.#..#..#######
#.....#.##..#.#.....#
#.###.#...#...#.###.#
#.###.#.##.##.#.###.#
#.###.#..#.#..#.###.#
#.....#..####.#.....#
#######.#.#.#.#######
........#..##........
#.##.###...##.#..#.##
...##..###.######.#.#
####..##.#.#.###...##
#.......#..#...###.#.
...####.###.####...#.
........#.##..#.#.##.
#######.#..###.##....
#.....#.###....#.###.
#.###.#..#..#.#####..
#.###.#.#..#..#..###.
#.###.#.###.#.#...#..
#.....#...#..#.#....#
#######.#.#..#...##..
`;
const drawn = (m: boolean[][]) => m.map((r) => r.map((v) => (v ? '#' : '.')).join('')).join('\n');

it('draws what another implementation draws', () => {
  expect(drawn(qr('tallylamp'))).toBe(TALLYLAMP.trim());
});
it('takes a larger code for a longer address and refuses what does not fit', () => {
  expect(qr('https://tallylamp.home.arpa/pair?code=KTRXWB')).toHaveLength(33);
  expect(qr('x'.repeat(213))).toHaveLength(57);
  expect(() => qr('x'.repeat(214))).toThrow(RangeError);
});
