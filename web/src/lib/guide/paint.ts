import { imageFor } from '../api/client';
import { glassOf, lookAt } from '../ui/glass';
import type { Program } from '../api/model';
import type { GuideChannel } from '../api/types';
import type { RecordState } from '../record';
import { clockTime, weekday } from '../format/time';
import { shortName } from '../format/words';
import { ICONS } from '../ui/icons';
import { cellAt, firstAfter, floorHalf, HALF, HOUR, type Cell } from './axis';
import type { GuideSource, Row } from './source.svelte';

/**
 * Draws the grid by hand.
 *
 * Every frame of a scroll may bring new rows, so this is the one place in the app that does not go through components: a fixed set
 * of row and box elements is dressed again and again, and nothing is written that is already so. Rows and boxes that cannot be seen
 * are not in the document. How it looks is in guide/Grid.svelte.
 *
 * What a browser really spends its time on here is not the rows but the layers: every transform, clip and sticky element is a
 * node it has to sort again whenever a row changes. So rows are placed with `top` (a layer for each made a scroll a quarter slower), the
 * channels share one sticky column, icons exist only where they show, and a box clips its text only when the text may not fit.
 *
 * Along the hours nothing at all is written in most frames. Every row is drawn an hour or more beyond both edges, and when that runs
 * short the rows are drawn again a few at a time, before anybody sees their end. The title of a long program that is cut by the channel
 * column is moved by a margin at rest. While the hours move it is sticky, because a margin would lag a frame behind; the titles that will
 * be cut soon are made so ahead of time. On a weak screen they wait for the rest.
 *
 * And nothing here asks the page where it is: an answer in the middle of drawing costs a layout. The grid says so (`moved`).
 */
export interface Metrics {
  /** All in CSS pixels. */
  head: number;
  row: number;
  minute: number;
  ruler: number;
  /** The width of a letter of a title, about. */
  letter: number;
}
export interface Marks {
  star(channel: GuideChannel): boolean;
  record(channel: string, p: Program): RecordState | undefined;
  bell(channel: string, start: number): boolean;
  /** The box the keyboard is on, for a screen reader. Asked when it is drawn, which may be after a scroll. */
  say(): string;
}
export interface Parts {
  scroller: HTMLElement;
  canvas: HTMLElement;
  ruler: HTMLElement;
  heads: HTMLElement;
  rows: HTMLElement;
  line: HTMLElement;
  /** The time on the ruler where the line begins. */
  tag: HTMLElement;
}
export interface Window {
  row0: number;
  row1: number;
  t0: number;
  t1: number;
}

/** Most rows in the document. */
const MOST = 40;
/** Boxes are drawn this far beyond both edges; with the hours moving, this far ahead, so that a row is not touched again for a while. */
const LEAD = HOUR;
const AHEAD = 4 * HOUR;
/** With less than this ahead of the edge it is a row's turn to be drawn again. */
const SHORT = 1.5 * HOUR;

interface BoxView {
  el: HTMLElement;
  /** The line or two inside. */
  in: HTMLElement;
  title: Text;
  sub: Text;
  bell: SVGElement | undefined;
  cell: Cell | undefined;
  left: number;
  width: number;
  gap: number;
  gone: number;
  /** The width its words may need. */
  need: number;
  /** How far they are moved to stay in sight. */
  shift: number;
  held: boolean;
  name: string;
  hue: string;
}
interface RowView {
  el: HTMLElement;
  head: HTMLElement;
  number: Text;
  name: Text;
  nameEl: HTMLElement;
  plate: HTMLElement;
  short: HTMLElement;
  starred: boolean;
  /** In the order they stand in; the last ones may be empty. */
  boxes: BoxView[];
  index: number;
  /** Where it was put, in px: the same row stands elsewhere once the rows have another height. */
  top: number;
  row: Row | undefined;
  stamp: number;
  /** The hours it is drawn for, and where on the canvas they are. */
  t0: number;
  t1: number;
  x0: number;
  x1: number;
  /** Where its boxes really begin and end: less, while listings are on their way. */
  lo: number;
  hi: number;
  epoch: number;
  logo: string | undefined;
  /** Whose logo it is: affiliates share one picture. */
  owner: string | undefined;
}

const el = (tag: string, name: string, ...inside: Node[]) => {
  const e = document.createElement(tag);
  e.className = name;
  e.append(...inside);
  return e;
};
function icon(name: 'star' | 'starOn' | 'bellOn' | 'play'): SVGElement {
  const NS = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(NS, 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('class', `i ${name}`);
  svg.setAttribute('aria-hidden', 'true');
  const d: { p?: string; f?: string } = ICONS[name];
  for (const [kind, path] of [
    ['p', d.p],
    ['f', d.f],
  ] as const) {
    if (!path) continue;
    const p = document.createElementNS(NS, 'path');
    p.setAttribute('d', path);
    p.setAttribute('class', kind);
    svg.append(p);
  }
  return svg;
}
const CAPITAL = /[A-Z\u00c0-\u00de0-9]/g;
/** How many letters wide two lines may be. Guessed on the safe side, because measuring costs a layout. */
const needs = (title: string, sub: string) =>
  4 + Math.max(title.length + (title.match(CAPITAL)?.length ?? 0) * 0.35, sub.length * 0.95);

export class Painter {
  metrics: Metrics = { head: 232, row: 48, minute: 6, ruler: 32, letter: 7 };
  /** The box the keyboard is on: a row and the start of its cell, or the channel itself. */
  at: { row: number; s: number; head: boolean } | undefined;
  h24 = false;
  now = 0;
  /** Logos wait while rows fly past. */
  rushing = false;
  /** A weak screen: cut titles wait until the hours have stopped. Later is better than thirty layers. */
  lean = false;
  /** Every channel here is a favorite: the star says nothing. */
  allStars = false;

  readonly #p: Parts;
  readonly #marks: Marks;
  #source: GuideSource | undefined;
  #views: RowView[] = [];
  #byEl = new Map<Element, RowView>();
  #ticks: { el: HTMLElement; text: Text; t: number; x: number; epoch: number; under: boolean }[] = [];
  #size = { w: 0, h: 0 };
  #top = 0;
  #left = 0;
  /** How far the hours moved in this step. */
  #pace = 0;
  /** The half hours on the ruler. */
  #ruled = { from: NaN, to: NaN };
  #epoch = 0;
  /** The hours are moving: this way, and with sticky titles. */
  #going = 0;
  #resting = false;
  #logos = new Map<string, HTMLImageElement>();
  #broken = new Set<string>();
  #box: HTMLElement;
  #star: HTMLElement;
  #play = el('span', 'go', icon('play'));
  #turn = 0;
  #active: HTMLElement | undefined;

  constructor(parts: Parts, marks: Marks) {
    this.#p = parts;
    this.#marks = marks;
    this.#box = el('div', 'box', el('div', 'in', el('span', 'title'), el('span', 'sub')));
    this.#box.setAttribute('role', 'gridcell');
    this.#star = el('button', 'fav', icon('star'), icon('starOn'));
    this.#star.setAttribute('type', 'button');
    this.#star.tabIndex = -1;
  }

  // ---- where things are ----

  get from(): number {
    return this.#source?.extent.from ?? 0;
  }
  x(t: number): number {
    return ((t - this.from) / 60) * this.metrics.minute;
  }
  t(x: number): number {
    return this.from + (x / this.metrics.minute) * 60;
  }
  /** Where the grid has been scrolled to. */
  moved(top: number, left: number): void {
    this.#pace = Math.abs(left - this.#left);
    this.#top = top;
    this.#left = left;
  }
  /** What can be seen, clear of the channel column and the ruler. */
  window(): Window {
    const m = this.metrics;
    const total = this.#source?.total ?? 0;
    const row0 = Math.max(0, Math.floor(this.#top / m.row));
    return {
      row0,
      row1: Math.max(row0 + 1, Math.min(total || Infinity, Math.ceil((this.#top + this.#size.h - m.ruler) / m.row))),
      t0: this.t(this.#left),
      t1: this.t(this.#left + this.#size.w - m.head),
    };
  }

  // ---- setting up ----

  use(source: GuideSource): void {
    this.#source = source;
    this.allStars = source.scope === 'fav';
    this.#ruled.from = NaN;
    this.#epoch++;
    if (this.#size.h) this.fit();
  }
  measure(m: Metrics, w: number, h: number): void {
    this.metrics = m;
    this.#size = { w, h };
    this.#p.rows.style.left = `${m.head}px`;
    this.#ruled.from = NaN;
    this.#epoch++;
    this.fit();
  }
  /** The canvas is as large as everything there is. */
  fit(): void {
    const s = this.#source;
    if (!s) return;
    const m = this.metrics;
    // Until the first answer the screen is full of rows that are coming.
    const high = (s.ready ? Math.max(1, s.total) : Math.ceil(this.#size.h / m.row)) * m.row;
    this.#p.canvas.style.width = `${m.head + this.x(s.extent.to)}px`;
    this.#p.canvas.style.height = `${m.ruler + high}px`;
  }
  /** Marks, the clock or the look changed: every box is looked at again. */
  again(): void {
    this.#epoch++;
  }

  #make(): RowView {
    const number = document.createTextNode('');
    const name = document.createTextNode('');
    const nameEl = el('span', 'name', name);
    const short = el('span', 'short');
    const plate = el('span', 'plate', short);
    const head = el('div', 'head', el('span', 'number', number), plate, nameEl);
    head.setAttribute('role', 'rowheader');
    const row = el('div', 'row');
    row.setAttribute('role', 'row');
    // The channel stands in a column of its own; to a screen reader it is the head of its row.
    const holder = el('span', 'holder', head);
    holder.id = `guide-head-${this.#views.length}`;
    row.setAttribute('aria-owns', holder.id);
    this.#p.rows.append(row);
    this.#p.heads.append(holder);
    const v: RowView = {
      el: row,
      head,
      number,
      name,
      nameEl,
      plate,
      short,
      starred: false,
      boxes: [],
      index: -1,
      top: NaN,
      row: undefined,
      stamp: -1,
      t0: NaN,
      t1: NaN,
      x0: NaN,
      x1: NaN,
      lo: 0,
      hi: 0,
      epoch: -1,
      logo: undefined,
      owner: undefined,
    };
    this.#byEl.set(row, v).set(head, v);
    return v;
  }
  #drop(v: RowView): void {
    v.el.remove();
    v.head.parentElement?.remove();
    this.#byEl.delete(v.el);
    this.#byEl.delete(v.head);
  }

  // ---- drawing ----

  /**
   * Draws what is missing. `dy` says which way people are going, so that side gets more of the spare rows; `dx` that the hours
   * move.
   */
  paint(dy = 0, dx = 0): Window {
    const w = this.window();
    const s = this.#source;
    if (!s || !this.#size.h) return w;
    const m = this.metrics;
    const seen = Math.ceil((this.#size.h - m.ruler) / m.row) + 1;
    // What is in reserve costs a little in every frame: a weak screen, which nobody scrolls that fast, keeps less of it.
    const count = Math.max(seen + 2, Math.min(MOST, seen + (this.lean ? 6 : 12)));
    while (this.#views.length < count) this.#views.push(this.#make());
    while (this.#views.length > count) this.#drop(this.#views.pop()!);
    const spare = count - seen;
    const before = dy > 0 ? Math.floor(spare / 4) : dy < 0 ? Math.ceil((spare * 3) / 4) : Math.floor(spare / 2);
    const rows = s.ready ? s.total : count;
    const first = Math.max(0, Math.min(rows - count, w.row0 - before));

    this.#rule(w);
    const turned = dx !== 0 && dx !== this.#going && !this.lean;
    if (turned) {
      if (!this.#going) this.#p.scroller.classList.add('sideways');
      this.#going = dx;
    }
    // Straight along the hours nobody sees the spare rows: they catch up when the scrolling rests or turns. Of the others a few in every
    // step get their new hours.
    const along = dx !== 0 && dy === 0;
    let turns = along ? this.#turns(w, dx) : 0;
    for (let k = 0; k < count; k++) {
      const i = first + ((((k - first) % count) + count) % count); // each row keeps its element while it is drawn
      const v = this.#views[k]!;
      if (along && v.index === i) {
        if (i < w.row0 || i >= w.row1) continue;
        const room = this.#room(v, w, dx);
        if (room === Infinity || (room > this.#pace && turns-- <= 0)) continue;
      }
      this.#row(v, i < rows ? i : -1, w, dx, along);
    }
    if (turned) this.#hold(w);
    return w;
  }
  /** How many rows have to be drawn again in this step, so that all are before the first one runs out of hours. */
  #turns(w: Window, dx: number): number {
    let old = 0;
    let least = Infinity;
    for (const v of this.#views) {
      if (v.index < w.row0 || v.index >= w.row1) continue;
      const room = this.#room(v, w, dx);
      if (room === Infinity || room <= this.#pace) continue; // it can stay, or it cannot wait
      old++;
      least = Math.min(least, room);
    }
    const steps = Math.max(1, Math.floor(least / Math.max(1, this.#pace)) - 1);
    return Math.ceil(old / steps);
  }
  /**
   * How far the hours can still move that way before a row shows its end, in pixels. Infinite when it needs nothing: enough is drawn, or
   * there is no more. Nothing when it has to be drawn at once.
   */
  #room(v: RowView, w: Window, dx: number): number {
    const row = this.#source!.row(v.index);
    if (v.row !== row || v.epoch !== this.#epoch) return 0;
    const { from, to } = this.#source!.extent;
    const right = dx > 0 && v.t1 < to ? v.t1 - w.t1 : Infinity;
    const left = dx < 0 && v.t0 > from ? w.t0 - v.t0 : Infinity;
    const hours = Math.min(right, left);
    const room = hours < SHORT ? (hours / 60) * this.metrics.minute : Infinity;
    if (v.stamp === (row?.stamp ?? -1)) return room;
    // Listings have come for hours that were empty.
    return Math.min(room, dx > 0 ? v.hi - this.x(w.t1) : this.#left - v.lo);
  }
  /** The scrolling is over: everything that waited for that. */
  rest(): Window {
    this.rushing = false;
    if (this.#going) {
      this.#going = 0;
      this.#p.scroller.classList.remove('sideways');
    }
    this.#resting = true;
    const w = this.paint();
    this.#resting = false;
    this.#hold(w);
    return w;
  }

  /** `turn`: it is this row's turn to be drawn again, although nobody would see the difference yet. */
  #row(v: RowView, i: number, w: Window, dx: number, turn: boolean): void {
    const s = this.#source!;
    if (i < 0) {
      if (v.index !== -1) v.el.hidden = v.head.hidden = true;
      v.index = -1;
      return;
    }
    const row = s.row(i);
    const top = i * this.metrics.row;
    if (v.top !== top) v.el.style.top = v.head.style.top = `${(v.top = top)}px`;
    if (v.index !== i) {
      if (v.index === -1) v.el.hidden = v.head.hidden = false;
      v.index = i;
      v.el.setAttribute('aria-rowindex', String(i + 1));
    } else if (
      !turn &&
      v.row === row &&
      v.stamp === (row?.stamp ?? -1) &&
      v.epoch === this.#epoch &&
      this.#covers(v, w)
    ) {
      if (!this.rushing && row && this.#logoOf(row.channel) !== v.logo) this.#logo(v, row.channel);
      return;
    }
    if (v.row !== row || v.stamp !== (row?.stamp ?? -1) || v.epoch !== this.#epoch) this.#head(v, row);
    v.row = row;
    v.stamp = row?.stamp ?? -1;
    v.epoch = this.#epoch;
    const lead = this.lean ? HALF : LEAD;
    v.t0 = Math.max(s.extent.from, floorHalf(w.t0 - (dx < 0 ? AHEAD : lead)));
    v.t1 = Math.min(s.extent.to, floorHalf(w.t1 + (dx > 0 ? AHEAD : lead)) + HALF);
    const x0 = Math.round(this.x(v.t0));
    const x1 = Math.round(this.x(v.t1));
    // A row is no wider than what is drawn of it: a browser paints again whatever reaches out of the part it keeps ready. For the same
    // reason the column of channels has no height of its own.
    if (v.x1 - v.x0 !== x1 - x0) v.el.style.width = `${x1 - x0}px`;
    if (v.x0 !== x0) v.el.style.left = `${x0}px`;
    v.x0 = x0;
    v.x1 = x1;
    const name = row ? 'row' : 'row coming';
    if (v.el.className !== name) v.el.className = name;

    // Boxes that stay keep their element; the others are dressed for what is new.
    const list = row ? s.cells(row) : [];
    const want: Cell[] = [];
    for (let k = firstAfter(list, v.t0); k < list.length && list[k]!.s < v.t1; k++) want.push(list[k]!);
    v.lo = want.length ? this.x(want[0]!.s) : Infinity;
    v.hi = want.length ? this.x(want[want.length - 1]!.e) : -Infinity;
    this.#fill(v, want);
    let end = 0;
    for (let k = 0; k < want.length; k++) {
      const b = v.boxes[k]!;
      this.#dress(b, v);
      // Boxes follow each other; this is the hole before one, and for the first all that is not drawn.
      const gap = b.left - end;
      if (gap !== b.gap) b.el.style.marginLeft = `${(b.gap = gap)}px`;
      end = b.left + b.width + 2;
      this.#keep(b, v.x0);
    }
  }

  /** Enough of a row is drawn: what can be seen, and with the hours at rest most of the reserve on both sides as well. */
  #covers(v: RowView, w: Window): boolean {
    const { from, to } = this.#source!.extent;
    const spare = this.#resting ? (this.lean ? HALF : LEAD) * 0.75 : 0;
    return (v.t0 <= w.t0 - spare || v.t0 <= from) && (v.t1 >= w.t1 + spare || v.t1 >= to);
  }

  /** Gives every wanted cell an element, in order. Elements that already show one of them stay. */
  #fill(v: RowView, want: readonly Cell[]): void {
    const old = v.boxes;
    const byStart = new Map<number, BoxView>();
    for (const b of old) if (b.cell) byStart.set(b.cell.s, b);
    const out: BoxView[] = [];
    let stay = 0;
    for (const c of want) {
      const b = byStart.get(c.s);
      if (b) {
        byStart.delete(c.s);
        stay++;
      }
      out.push(b as BoxView);
    }
    if (stay === 0) {
      // A new row: the same elements in the same order say something else.
      while (old.length < want.length) old.push(this.#blank(v.el));
      old.forEach((b, k) => this.#show(b, want[k]));
      return;
    }
    const free = old.filter((b) => !b.cell || byStart.get(b.cell.s) === b);
    for (const b of free) if (b.cell) v.el.append(b.el); // what has been left behind goes to the end
    for (let k = 0; k < want.length; k++) out[k] ??= free.pop() ?? this.#blank(v.el);
    let next = v.el.firstElementChild;
    for (let k = 0; k < want.length; k++) {
      const b = out[k]!;
      this.#show(b, want[k]);
      if (b.el === next) next = next.nextElementSibling;
      else v.el.insertBefore(b.el, next);
    }
    for (const b of free) {
      this.#show(b, undefined);
      out.push(b);
    }
    v.boxes = out;
  }
  #show(b: BoxView, cell: Cell | undefined): void {
    if (!b.cell !== !cell) b.el.hidden = !cell;
    b.cell = cell;
  }

  #blank(row: HTMLElement): BoxView {
    const e = this.#box.cloneNode(true) as HTMLElement;
    const inside = e.firstElementChild as HTMLElement;
    const [title, sub] = inside.children as unknown as [HTMLElement, HTMLElement];
    e.hidden = true;
    row.append(e);
    return {
      el: e,
      in: inside,
      title: title.appendChild(document.createTextNode('')),
      sub: sub.appendChild(document.createTextNode('')),
      bell: undefined,
      cell: undefined,
      left: NaN,
      width: NaN,
      gap: NaN,
      gone: 0,
      need: 0,
      shift: 0,
      held: false,
      name: 'box',
      hue: '',
    };
  }

  #dress(b: BoxView, v: RowView): void {
    const c = b.cell!;
    const { x0, x1, index: i } = v;
    const { now } = this;
    const m = this.metrics;
    const left = Math.max(x0, Math.round(this.x(c.s))) - x0;
    const width = Math.min(x1, Math.round(this.x(c.e))) - x0 - left - 2;
    b.left = left;
    if (width !== b.width) b.el.style.width = `${(b.width = width)}px`;

    const p = c.p;
    const channel = v.row!.channel;
    const on = c.s <= now && now < c.e;
    const past = c.e <= now;
    const back = past && !!channel.catchup && c.s > now - channel.catchup * 86_400;
    const at = this.at;
    const active = at?.row === i && !at.head && at.s === c.s;

    const title = p
      ? p.t
      : c.bare
        ? `${channel.name}, ${channel.lock === 'shut' ? 'locked' : 'no program information'}`
        : 'No program information';
    if (b.title.data !== title) b.title.data = title;
    const f = p?.f ?? 0;
    const words = f & 2 ? 'Live' : f & 16 ? 'Premiere' : f & 1 ? 'New' : '';
    const second = p?.sub ? (words ? `${words}, ${p.sub}` : p.sub) : words;
    const sub = second && `\n${second}`;
    if (b.sub.data !== sub) b.sub.data = sub;

    let name = 'box';
    if (!p) name += ' none';
    else {
      if (on) name += ' on';
      else if (past && !back) name += ' past';
      else if (p.h && p.h !== 'general') name += ' kind';
      const planned = this.#marks.record(channel.key, p);
      if (planned) name += planned === 'recording' ? ' keeps' : planned === 'conflict' ? ' keeps clash' : ' keeps due';
      if (this.#marks.bell(channel.key, p.s)) {
        name += ' told';
        if (!b.bell) b.in.prepend((b.bell = icon('bellOn')));
      }
    }
    if (sub) name += ' two';
    b.need = needs(title, second) * m.letter;
    if (width < m.letter * 5) name += ' tiny';
    else if (b.need > width - b.shift) name += ' long';
    if (active) name += ' at';
    if (b.held) name += ' held';
    if (name !== b.name) b.el.className = b.name = name;

    const hue = p ? (p.h ?? (on || active ? channel.hue : '')) : '';
    if (hue !== b.hue) {
      b.hue = hue;
      if (hue) b.el.dataset.hue = hue;
      else delete b.el.dataset.hue;
    }
    const gone = on ? Math.round(this.x(now)) - x0 - left : 0;
    if (gone !== b.gone) {
      b.gone = gone;
      b.el.style.setProperty('--gone', `${gone}px`);
    }
    if (active && this.#active !== b.el) this.#point(b.el);
  }
  /** Moves the words of the boxes that are cut by the channel column. */
  #hold(w: Window): void {
    for (const v of this.#views)
      if (v.index >= 0) for (const b of v.boxes) if (b.cell) this.#keep(b, v.x0, v.index >= w.row0 && v.index < w.row1);
  }
  #keep(b: BoxView, x0: number, seen = true): void {
    const over = this.#left - x0 - b.left;
    const cut = over > 0 && b.width - over > 0;
    // Ahead of time, for as long as the row will not be touched again: in the frame that cuts a title there is nothing left to do.
    const far = ((AHEAD - SHORT) / 60) * this.metrics.minute;
    const comes = this.#going > 0 ? over > -far && b.width > over : over > 0 && b.width - over > -far;
    const held = this.#going !== 0 && seen && comes && b.width > 60;
    if (held !== b.held) {
      b.held = held;
      b.el.className = b.name = held ? `${b.name} held` : b.name.replace(' held', '');
    }
    const shift = cut && !held ? Math.min(over, Math.max(0, b.width - this.metrics.letter * 3)) : 0;
    if (shift !== b.shift) {
      b.shift = shift;
      b.in.style.marginLeft = shift ? `${shift}px` : '';
      // What is left may be too narrow for the words, or wide enough again.
      const long = b.need > b.width - shift && b.width >= this.metrics.letter * 5;
      if (long !== b.name.includes(' long'))
        b.el.className = b.name = long ? `${b.name} long` : b.name.replace(' long', '');
    }
  }

  // ---- the channels ----

  /** The logo to draw, unless it turned out not to be there. */
  #logoOf = (c: GuideChannel | undefined) => (c?.logo && !this.#broken.has(c.logo) ? c.logo : undefined);

  #head(v: RowView, row: Row | undefined): void {
    const c = row?.channel;
    const logo = this.#logoOf(c);
    const number = c?.number ? String(c.number) : '';
    if (v.number.data !== number) v.number.data = number;
    const name = c?.name ?? '';
    if (v.name.data !== name) {
      v.name.data = name;
      // Two short lines cannot be cut, so only long names pay for being able to.
      const long = name.length > 20 ? 'name long' : 'name';
      if (v.nameEl.className !== long) v.nameEl.className = long;
    }
    const short = c && !logo ? shortName(c.name) : '';
    if (v.short.textContent !== short) {
      v.short.textContent = short;
      v.short.style.setProperty('--n', String(Math.max(3, short.length)));
    }
    const plate = `plate ${logo ? glassOf(logo, c!.plate) : c ? 'drawn' : ''}`;
    if (v.plate.className !== plate) v.plate.className = plate;
    const hue = !logo && c ? c.hue : '';
    if ((v.head.dataset.hue ?? '') !== hue) {
      if (hue) v.head.dataset.hue = hue;
      else delete v.head.dataset.hue;
    }
    const starred = !!c && !this.allStars && this.#marks.star(c);
    if (starred !== v.starred) {
      v.starred = starred;
      if (starred) v.head.append(el('span', 'mine', icon('starOn')));
      else v.head.querySelector('.mine')?.remove();
    }
    const at = !!this.at?.head && this.at.row === v.index;
    const cls = at ? 'head at' : 'head';
    if (v.head.className !== cls) v.head.className = cls;
    if (at && this.#active !== v.head) this.#point(v.head);
    if (v.logo !== logo || v.owner !== c?.key) {
      v.plate.querySelector('img')?.remove();
      v.logo = undefined;
      v.owner = c?.key;
      if (c && logo && (!this.rushing || this.#logos.has(c.key))) this.#logo(v, c);
    }
  }

  /** Logos that were drawn before come back at once: the element itself is kept, one for each channel. */
  #logo(v: RowView, c: GuideChannel): void {
    let img = this.#logos.get(c.key);
    if (!img) {
      img = new Image();
      img.alt = '';
      img.decoding = 'async';
      img.draggable = false;
      img.onerror = () => {
        this.#broken.add(c.logo!);
        this.#logos.delete(c.key);
        if (v.owner === c.key) this.#head(v, v.row);
      };
      if (!c.plate)
        img.onload = () => {
          lookAt(c.logo!, img!);
          if (v.owner === c.key) this.#head(v, v.row);
        };
      img.src = imageFor(c.logo!, 56);
    } else this.#logos.delete(c.key);
    this.#logos.set(c.key, img);
    if (this.#logos.size > 400) this.#logos.delete(this.#logos.keys().next().value!);
    v.logo = c.logo;
    v.plate.prepend(img);
  }

  /** The row under the mouse: it gets the star, and the channel its play sign. */
  hover(index: number, onHead: boolean): void {
    const v = this.#views.find((x) => x.index === index);
    const c = v?.row?.channel;
    if (!v || !c || this.rushing) {
      this.#star.remove();
      this.#play.remove();
      return;
    }
    const starred = this.#marks.star(c);
    this.#star.classList.toggle('starred', starred);
    this.#star.setAttribute('aria-label', starred ? 'Remove from favorites' : 'Add to favorites');
    if (this.#star.parentElement !== v.head) v.head.append(this.#star);
    if (!onHead) this.#play.remove();
    else if (this.#play.parentElement !== v.plate) v.plate.append(this.#play);
  }

  // ---- the hours ----

  /** The half hours over the grid, an hour beyond both edges. */
  #rule(w: Window): void {
    const { extent } = this.#source!;
    const r = this.#ruled;
    if (r.from <= Math.max(extent.from, w.t0) && r.to >= Math.min(extent.to, w.t1)) return;
    const first = (r.from = Math.max(extent.from, floorHalf(w.t0 - HOUR)));
    r.to = Math.min(extent.to, floorHalf(w.t1 + HOUR) + HALF);
    const n = Math.floor((r.to - first) / HALF);
    while (this.#ticks.length < n) {
      const text = document.createTextNode('');
      const e = el('span', 'tick', text);
      this.#p.ruler.append(e);
      this.#ticks.push({ el: e, text, t: NaN, x: NaN, epoch: -1, under: false });
    }
    const all = this.#ticks.length;
    const from = Math.round(first / HALF);
    this.#ticks.forEach((k, i) => {
      // Every half hour keeps its element while it is drawn, so moving on writes only the new ones.
      const at = (((i - from) % all) + all) % all;
      if (k.el.hidden !== at >= n) k.el.hidden = at >= n;
      const t = first + at * HALF;
      const x = Math.round(this.x(t));
      if (at >= n || (k.t === t && k.x === x && k.epoch === this.#epoch)) return;
      k.t = t;
      k.epoch = this.#epoch;
      const d = new Date(t * 1000);
      const day = d.getHours() === 0 && d.getMinutes() === 0;
      const time = clockTime(t, this.h24);
      k.x = x;
      k.el.style.left = `${this.metrics.head + k.x}px`;
      k.el.classList.toggle('day', day);
      k.text.data = day ? weekday(t) : this.h24 ? time : d.getMinutes() ? time.slice(0, -3) : time.replace(':00', '');
    });
    this.#clear();
  }
  /** The time of now stands on the ruler too: an hour under it steps aside. */
  #clear(): void {
    const x = Math.round(this.x(this.now));
    const [before, after] = [this.metrics.minute * 10, this.metrics.minute * 4];
    for (const k of this.#ticks) {
      const under = k.x > x - before && k.x < x + after;
      if (under !== k.under) k.el.classList.toggle('under', (k.under = under));
    }
  }

  /** Time went on: the line, and what is on. */
  tick(now: number): void {
    this.now = now;
    const x = `${this.metrics.head + Math.round(this.x(now))}px`;
    this.#p.line.style.left = this.#p.tag.style.left = x;
    this.#p.tag.firstChild!.nodeValue = clockTime(now, this.h24);
    this.#clear();
    for (const v of this.#views) if (v.index >= 0 && v.row) for (const b of v.boxes) if (b.cell) this.#dress(b, v);
  }

  // ---- the box the keyboard is on ----

  point(at: Painter['at']): void {
    const was = this.at;
    this.at = at;
    for (const v of this.#views) {
      if (v.index < 0 || (v.index !== was?.row && v.index !== at?.row)) continue;
      const head = at?.row === v.index && at.head;
      v.head.classList.toggle('at', head);
      if (head) this.#point(v.head);
      if (v.row) for (const b of v.boxes) if (b.cell) this.#dress(b, v);
    }
  }
  /** Tells a screen reader which box it is. Two names in turn, because the same name again says nothing. */
  #point(e: HTMLElement): void {
    this.#active?.removeAttribute('id');
    this.#active?.removeAttribute('aria-label');
    e.id = `guide-at-${(this.#turn ^= 1)}`;
    e.setAttribute('aria-label', this.#marks.say());
    this.#active = e;
    this.#p.scroller.setAttribute('aria-activedescendant', e.id);
  }
  /** The element of the box, when it is drawn. */
  get active(): HTMLElement | undefined {
    return this.#active?.isConnected && !this.#active.hidden ? this.#active : undefined;
  }

  /** What is under a pointer; `x` counts from the left edge of the grid. */
  under(target: EventTarget | null, x: number): { row: number; cell?: Cell; head: boolean } | undefined {
    if (!(target instanceof Element)) return undefined;
    const e = target.closest('.row, .head');
    const v = e && this.#byEl.get(e);
    if (!v || v.index < 0) return undefined;
    if (e === v.head) return { row: v.index, head: true };
    if (!v.row) return undefined;
    const cell = cellAt(this.#source!.cells(v.row), this.t(this.#left + x - this.metrics.head));
    return { row: v.index, head: false, ...(cell ? { cell } : {}) };
  }

  destroy(): void {
    for (const v of this.#views) this.#drop(v);
    this.#views = [];
    this.#logos.clear();
  }
}
