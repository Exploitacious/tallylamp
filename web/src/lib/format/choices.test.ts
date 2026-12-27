import { describe, expect, it } from 'vitest';
import { subtitleSizes, subtitleStep } from './choices';

const shown = (percent: number) => subtitleSizes[subtitleStep(percent)]!.percent;

describe('the size of subtitles', () => {
  it('is one of its own steps as that step', () => {
    for (const s of subtitleSizes) expect(shown(s.percent)).toBe(s.percent);
  });
  it('set in another app, in between or past the ends, is shown as the nearest step', () => {
    // Every size the server takes that Settings used to step through.
    expect([50, 125, 150, 175, 200, 225, 250].map(shown)).toEqual([75, 130, 130, 170, 220, 220, 220]);
  });
});
