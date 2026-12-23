import { describe, expect, it } from 'vitest';
import { cuesAt } from './cues';

const cue = (startTime: number, endTime: number, text: string, line: number | 'auto' = 'auto', snapToLines = true) =>
  ({ startTime, endTime, text, line, snapToLines }) as VTTCue;
const track = (...cues: VTTCue[]) => ({ cues }) as unknown as TextTrack;
const words = (t: TextTrack, at: number) => cuesAt(t, at).map((l) => l.cue.text);

describe('subtitles at a moment', () => {
  const t = track(cue(1, 4, 'one'), cue(4, 6, 'two'), cue(5, 9, 'both'), cue(20, 21, ' '));
  it('shows what has started and not ended', () => {
    expect(words(t, 0.9)).toEqual([]);
    expect(words(t, 1)).toEqual(['one']);
    expect(words(t, 4)).toEqual(['two']);
    expect(words(t, 5.5)).toEqual(['two', 'both']);
    expect(words(t, 9)).toEqual([]);
    expect(words(t, 20.5)).toEqual([]); // an empty one is nothing
  });
  it('is nothing without a track or before it has loaded', () => {
    expect(cuesAt(undefined, 5)).toEqual([]);
    expect(cuesAt({ cues: null } as unknown as TextTrack, 5)).toEqual([]);
  });
  it('puts the rows of live captions in reading order and high ones at the top', () => {
    const live = track(
      cue(1, 4, 'lower', 15),
      cue(1, 4, 'upper', 14),
      cue(1, 4, 'name', 2),
      cue(1, 4, 'sign', 10, false),
    );
    expect(cuesAt(live, 2).map((l) => [l.cue.text, l.top])).toEqual([
      ['name', true],
      ['sign', true],
      ['upper', false],
      ['lower', false],
    ]);
  });
});
