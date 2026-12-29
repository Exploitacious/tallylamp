import { beforeEach, describe, expect, it } from 'vitest';
import { cellsOf, HOUR, type Cell } from './axis';
import { Painter, type Parts } from './paint';
import type { GuideSource, Row } from './source.svelte';

/**
 * What the grid writes into the page while it moves. A browser pays for every write with a style, a layout or a paint, and a television
 * has 16 ms for all of it: so along the hours most steps must write nothing, and nothing may come at once for every row.
 */
const T0 = 1_766_000_000 - (1_766_000_000 % HOUR);
const DAYS = 3;
const MINUTE = 6;
const px = (hours: number) => hours * 60 * MINUTE;

let rows: Row[];
let parts: Parts;
let painter: Painter;
let seen: MutationObserver;
let left = 0;

const programs = (n: number, to = DAYS * 24) =>
  Array.from({ length: to * 2 }, (_, k) => ({
    s: T0 + k * HOUR * 0.5,
    e: T0 + (k + 1) * HOUR * 0.5,
    t: `Row ${n} at ${k}`,
  }));
const row = (n: number, to?: number): Row => ({
  channel: { key: `c${n}`, name: `Channel ${n}`, number: n, hue: 'news' } as Row['channel'],
  programs: programs(n, to),
  have: new Set([0]),
  stamp: 1,
});
const cells = new WeakMap<Row, { stamp: number; list: Cell[] }>();
const source = {
  scope: 'x',
  ready: true,
  get total() {
    return rows.length;
  },
  extent: { from: T0, to: T0 + DAYS * 24 * HOUR },
  row: (i: number) => rows[i],
  cells: (r: Row) => {
    const had = cells.get(r);
    if (had?.stamp === r.stamp) return had.list;
    const list = cellsOf(r.programs, T0, r.programs[r.programs.length - 1]?.e ?? T0);
    cells.set(r, { stamp: r.stamp, list });
    return list;
  },
} as unknown as GuideSource;

const el = () => document.body.appendChild(document.createElement('div'));
/** The rows that were written to since the last question. */
function touched(): Set<Element> {
  const out = new Set<Element>();
  for (const m of seen.takeRecords()) {
    const at = m.target instanceof Element ? m.target : m.target.parentElement;
    const r = at?.closest('.row');
    if (r) out.add(r);
  }
  return out;
}
const drawnTo = (r: Element) => parseFloat((r as HTMLElement).style.left) + parseFloat((r as HTMLElement).style.width);
function step(by: number) {
  left += by;
  painter.moved(0, left);
  painter.paint(0, Math.sign(by));
}

beforeEach(() => {
  document.body.replaceChildren();
  rows = Array.from({ length: 200 }, (_, n) => row(n));
  parts = { scroller: el(), canvas: el(), ruler: el(), heads: el(), rows: el(), line: el(), tag: el() };
  parts.tag.append('');
  painter = new Painter(parts, { star: () => false, record: () => undefined, bell: () => false, say: () => '' });
  painter.use(source);
  left = px(10);
  painter.moved(0, left);
  painter.measure({ head: 232, row: 48, minute: MINUTE, ruler: 32, letter: 7 }, 1232, 752);
  painter.tick(T0 + 10 * HOUR);
  painter.rest();
  seen = new MutationObserver(() => undefined);
  seen.observe(document.body, { subtree: true, childList: true, attributes: true, characterData: true });
});

describe('scrolling along the hours', () => {
  it('writes nothing in most steps, never touches many rows in one, and never shows the end of a row', () => {
    step(30); // the first one makes titles sticky
    touched();
    const inSight = Math.ceil((752 - 32) / 48);
    let quiet = 0;
    let most = 0;
    for (let i = 0; i < 300; i++) {
      step(30);
      const n = touched().size;
      if (n === 0) quiet++;
      most = Math.max(most, n);
      const ends = [...parts.rows.querySelectorAll('.row')].slice(0, inSight).map(drawnTo);
      expect(Math.min(...ends)).toBeGreaterThanOrEqual(left + 1000);
    }
    expect(quiet).toBeGreaterThan(150);
    expect(most).toBeLessThanOrEqual(3);
  });

  it('does the same on the way back', () => {
    left = px(60);
    painter.moved(0, left);
    painter.paint();
    painter.rest();
    step(-30);
    touched();
    let quiet = 0;
    for (let i = 0; i < 200; i++) {
      step(-30);
      if (touched().size === 0) quiet++;
      expect(parseFloat((parts.rows.firstElementChild as HTMLElement).style.left)).toBeLessThanOrEqual(left);
    }
    expect(quiet).toBeGreaterThan(100);
  });

  it('draws all of it at once after a jump', () => {
    step(px(20));
    const ends = [...parts.rows.querySelectorAll('.row:not([hidden])')].slice(0, 15).map(drawnTo);
    expect(Math.min(...ends)).toBeGreaterThanOrEqual(left + 1000);
  });
});

describe('listings that arrive', () => {
  it('are drawn in the rows they are for, and nowhere else', () => {
    for (const n of [2, 5]) {
      rows[n]!.programs = rows[n]!.programs.map((p) => ({ ...p, t: 'Something else' }));
      rows[n]!.stamp++;
    }
    painter.paint();
    expect(touched().size).toBe(2);
    painter.paint();
    expect(touched().size).toBe(0);
  });

  it('take their turn while the hours move', () => {
    step(30);
    touched();
    for (const r of rows) r.stamp++; // the next hours of every row
    step(30);
    expect(touched().size).toBeLessThanOrEqual(3);
    painter.rest();
    for (const r of rows) r.programs = r.programs.map((p) => ({ ...p, t: 'New' }));
    for (const r of rows) r.stamp++;
    painter.paint();
    expect(touched().size).toBeGreaterThan(15);
  });
});

describe('a planned recording', () => {
  it('is marked in its cell by what became of it', () => {
    const states = ['recording', 'scheduled', 'waiting', 'conflict'] as const;
    document.body.replaceChildren();
    parts = { scroller: el(), canvas: el(), ruler: el(), heads: el(), rows: el(), line: el(), tag: el() };
    parts.tag.append('');
    painter = new Painter(parts, {
      star: () => false,
      // The first four rows, one state each.
      record: (c) => states[Number(c.slice(1))],
      bell: () => false,
      say: () => '',
    });
    painter.use(source);
    painter.moved(0, left);
    painter.measure({ head: 232, row: 48, minute: MINUTE, ruler: 32, letter: 7 }, 1232, 752);
    painter.tick(T0 + 10 * HOUR);
    painter.rest();
    const marks = [...parts.rows.querySelectorAll('.row')]
      .slice(0, 5)
      .map((r) => ['keeps', 'due', 'clash'].filter((m) => r.querySelector('.box')!.classList.contains(m)).join(' '));
    expect(marks).toEqual(['keeps', 'keeps due', 'keeps due', 'keeps clash', '']);
  });
});
