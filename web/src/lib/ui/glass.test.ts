import { describe, expect, it } from 'vitest';
import { glassFor } from './glass';

describe('the glass behind a logo', () => {
  it.each([
    ['black letters on nothing', [0, 0, 0, 255, 0, 0, 0, 0, 0, 0, 0, 0], 'light'],
    ['white letters on nothing', [255, 255, 255, 255, 0, 0, 0, 0], 'dark'],
    ['nothing at all', [0, 0, 0, 0], 'dark'],
    ['mostly dark with a bright dot', [20, 24, 30, 255, 20, 24, 30, 255, 20, 24, 30, 255, 250, 200, 0, 255], 'light'],
  ] as const)('%s', (_, px, want) => expect(glassFor(px)).toBe(want));
});
