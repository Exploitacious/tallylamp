import { describe, expect, it } from 'vitest';
import {
  beginsAt,
  chapterPieces,
  Drag,
  Hold,
  joined,
  momentAt,
  partOf,
  programPieces,
  reelSpan,
  skippable,
  within,
} from './scrub';

const film = { from: 0, to: 6000 };

describe('a finger on the bar', () => {
  it('is exactly under the finger while it stays near', () => {
    const d = new Drag(film, 1000, 100);
    expect(d.at).toBe(600);
    expect(d.move(film, 500, 10)).toBe(3000);
    expect(d.move(film, 1400, 0)).toBe(6000);
    expect(d.move(film, 900, 0)).toBe(5400); // coming back from past the end does not lag behind
  });
  it('moves slower the further it is pulled away, and never jumps when it returns', () => {
    const d = new Drag(film, 1000, 500);
    d.move(film, 500, 130);
    expect(d.say).toBe('Slow seeking');
    expect(d.move(film, 600, 130)).toBeCloseTo(3000 + 100 * 6 * 0.2);
    expect(d.move(film, 610, 250)).toBeCloseTo(3120 + 10 * 6 * 0.05);
    const before = d.at;
    expect(d.move(film, 611, 0)).toBeCloseTo(before + 6);
  });
  it('stays on a bar that has no length', () => {
    const d = new Drag({ from: 5, to: 5 }, 0, 40);
    expect(d.move({ from: 5, to: 5 }, 80, 0)).toBe(5);
    expect(partOf({ from: 5, to: 5 }, 5)).toBe(0);
    expect(momentAt(film, 2)).toBe(6000);
  });
});

describe('a held key', () => {
  it('starts slow, gets faster, and ignores repeats that come too fast', () => {
    const h = new Hold();
    expect(h.step(5, false, 0)).toBe(5);
    expect(h.step(5, true, 40)).toBe(0);
    expect(h.step(5, true, 500)).toBe(5);
    expect(h.step(5, true, 2000)).toBe(15);
    expect(h.step(5, true, 4000)).toBe(30);
    expect(h.step(5, true, 9000)).toBe(60);
  });
  it('starts over for a new press and for the other way', () => {
    const h = new Hold();
    h.step(5, false, 0);
    h.step(5, true, 9000);
    expect(h.step(-5, true, 9200)).toBe(-5);
    expect(h.step(5, false, 9300)).toBe(5);
  });
});

describe('pieces', () => {
  it('cuts live at the programs and leaves what the guide does not know without a name', () => {
    const p = programPieces({ from: 100, to: 1000 }, [
      { s: 600, e: 900, t: 'Second' },
      { s: 0, e: 400, t: 'First' },
      { s: 1000, e: 2000, t: 'Later' },
    ]);
    expect(p.map((x) => [x.from, x.to, x.title])).toEqual([
      [100, 400, 'First'],
      [400, 600, ''],
      [600, 900, 'Second'],
      [900, 1000, ''],
    ]);
  });
  it('is one piece without a guide, and survives programs that overlap', () => {
    expect(programPieces({ from: 0, to: 60 }, [])).toHaveLength(1);
    const p = programPieces({ from: 0, to: 100 }, [
      { s: 0, e: 60, t: 'A' },
      { s: 30, e: 100, t: 'B' },
    ]);
    expect(p.map((x) => [x.from, x.to])).toEqual([
      [0, 60],
      [60, 100],
    ]);
  });
  it('cuts a film at its chapters from its first second to its last', () => {
    const p = chapterPieces(1000, [
      { start: 90, name: 'Two' },
      { start: 2, name: 'One' },
      { start: 1200, name: 'Beyond' },
    ]);
    expect(p.map((x) => [x.from, x.to, x.title])).toEqual([
      [0, 90, 'One'],
      [90, 1000, 'Two'],
    ]);
    expect(chapterPieces(1000, [{ start: 0, name: 'Everything' }])[0]!.title).toBe('');
  });
  it('makes one stretch of what overlaps', () => {
    // What is in the house and what the browser holds often start at the same second.
    expect(
      joined([
        [0, 40],
        [90, 100],
        [0, 12],
        [40, 60],
      ]),
    ).toEqual([
      [0, 60],
      [90, 100],
    ]);
  });
  it('keeps what is inside', () => {
    expect(
      within(
        [
          [0, 10],
          [20, 30],
        ],
        { from: 5, to: 22 },
      ),
    ).toEqual([
      [5, 10],
      [20, 22],
    ]);
  });
});

describe('what can be skipped', () => {
  const ch = [
    { start: 0, name: 'Previously on' },
    { start: 40, name: 'Intro' },
    { start: 100, name: 'Chapter 1' },
    { start: 2500, name: 'End Credits' },
  ];
  it('names the recap and the intro and ends where the next chapter begins', () => {
    expect(skippable(5, 2600, ch)).toEqual({ to: 40, label: 'Skip recap' });
    expect(skippable(41, 2600, ch)).toEqual({ to: 100, label: 'Skip intro' });
    expect(skippable(99, 2600, ch)).toBeUndefined();
    expect(skippable(500, 2600, ch)).toBeUndefined();
    expect(skippable(500, 2600, undefined)).toBeUndefined();
  });
});

describe('the ends of the bar of live television', () => {
  const live = { windowStart: 10_000, edge: 10_060, programs: [] };
  it('are ten minutes apart at least, from before what can be played on a channel that just came on', () => {
    expect(reelSpan(live, 10_060, true)).toEqual({ from: 9460, to: 10_060 });
  });
  it('are where the buffer begins and now, once there is more than that', () => {
    expect(reelSpan({ ...live, edge: 13_000 }, 12_000, true)).toEqual({ from: 10_000, to: 13_000 });
  });
  it('begin with the program that is on where the provider keeps the past', () => {
    const on = { t: 'News', s: 9000, e: 14_000 };
    expect(reelSpan({ ...live, catchup: 3, programs: [on] }, 10_060, true).from).toBe(9000);
  });
});

describe('the words about where the buffer begins', () => {
  it('stand where it begins, and never past the end of the bar', () => {
    expect(beginsAt(100, 120, 800, undefined)).toBe(100);
    expect(beginsAt(760, 120, 800, undefined)).toBe(680);
  });
  it('give way to the time on the knob', () => {
    expect(beginsAt(760, 120, 800, { at: 700, wide: 60 })).toBeUndefined();
    expect(beginsAt(100, 120, 800, { at: 260, wide: 60 })).toBe(100);
    expect(beginsAt(400, 120, 800, { at: 100, wide: 60 })).toBe(400);
  });
});
