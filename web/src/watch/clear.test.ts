import { describe, expect, it } from 'vitest';
import { clearOf, type Box } from './clear';

const box = (left: number, top: number, right: number, bottom: number): Box => ({ left, top, right, bottom });
/** Whether the room that is left touches any of them. */
function touches(w: number, h: number, over: Box[]) {
  const r = clearOf(w, h, over);
  const room = box(r.left, r.top, w - r.right, h - r.bottom);
  return over.filter((o) => o.left < room.right && o.right > room.left && o.top < room.bottom && o.bottom > room.top);
}

describe('the room for captions between the controls', () => {
  it('is the whole picture while nothing lies over it', () => {
    expect(clearOf(1440, 900, [])).toEqual(box(0, 0, 0, 0));
  });
  it('stands above the bar and below the head of the page', () => {
    const bar = box(0, 760, 1440, 900);
    const head = box(16, 16, 1424, 60);
    expect(clearOf(1440, 900, [bar, head])).toEqual({ left: 0, right: 0, top: 64, bottom: 144 });
  });
  it('goes above a button at the foot, and beside a card where that leaves more', () => {
    expect(clearOf(1440, 900, [box(1240, 832, 1416, 876)]).bottom).toBe(900 - 828);
    const card = box(396, 100, 828, 262); // next episode on a phone held sideways, over the bar
    const room = clearOf(844, 390, [box(0, 300, 844, 390), card]);
    expect(room).toEqual({ left: 0, top: 0, right: 844 - 392, bottom: 390 - 296 });
  });
  it('touches none of what is there, whatever is there', () => {
    const over = [box(0, 0, 390, 40), box(250, 150, 380, 190), box(20, 160, 120, 200), box(150, 60, 380, 130)];
    expect(touches(390, 219, over)).toEqual([]);
  });
});
