<script lang="ts" module>
  import type { Cell } from '../lib/guide/axis';
  import type { GuideChannel } from '../lib/api';

  /** A box in the grid, or a channel (`head`). */
  export interface Pointed {
    index: number;
    channel: GuideChannel;
    head: boolean;
    cell?: Cell | undefined;
    next?: Cell | undefined;
  }
  /** Where somebody left the grid. */
  export interface Place {
    top: number;
    /** The moment at the left edge; none when it stood at now. */
    left: number | undefined;
    index: number;
    key: string | undefined;
    time: number;
    live: boolean;
    head: boolean;
  }
</script>

<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { clock } from '../lib/clock.svelte';
  import { keys, navHost, scrollMode, type Dir } from '../lib/focus';
  import { cellAt, floorHalf, HALF, homeAt, HOUR } from '../lib/guide/axis';
  import { Painter, type Metrics } from '../lib/guide/paint';
  import { flagOf, programs, whenOf } from '../lib/guide/programs.svelte';
  import { recordingWords } from '../lib/record';
  import type { GuideSource } from '../lib/guide/source.svelte';
  import { marks, session } from '../lib/api';
  import { look } from '../lib/look.svelte';
  import { contextMenu, menu, rem, type MenuItems } from '../lib/ui';

  interface Props {
    source: GuideSource;
    /** Sizes in rem; the row follows the density. */
    size: { head: number; row: number; minute: number };
    /** Under a pointer or the keyboard: what the reader shows. */
    onpoint: (p: Pointed) => void;
    onopen: (p: Pointed) => void;
    onstar: (c: GuideChannel) => void;
    items: (p: Pointed) => MenuItems;
    /** Further left than the channels. */
    onleft?: () => void;
    /** Up from the first row. Returns whether something was there. */
    onup?: () => boolean;
    /** Somebody types: it is a filter. */
    ontype?: (text: string) => void;
    place?: Place | undefined;
    /** The half hour at the left edge, and whether that is where now belongs. */
    edge?: number;
    home?: boolean;
    /** Something to say in the corner over the channels. */
    corner?: string;
  }
  let {
    source,
    size,
    onpoint,
    onopen,
    onstar,
    items,
    onleft,
    onup,
    ontype,
    place,
    edge = $bindable(0),
    home = $bindable(true),
    corner = '',
  }: Props = $props();

  let scroller = $state<HTMLElement>();
  let canvas = $state<HTMLElement>();
  let ruler = $state<HTMLElement>();
  let heads = $state<HTMLElement>();
  let rows = $state<HTMLElement>();
  let line = $state<HTMLElement>();
  let tag = $state<HTMLElement>();
  let painter: Painter | undefined;
  let box = { left: 0, top: 0, w: 0, h: 0 };

  // ---- the cursor: a row and a moment, so it survives answers that arrive later ----

  const at = untrack(() =>
    place
      ? { row: place.index, time: place.time, live: place.live, head: place.head }
      : { row: 0, time: 0, live: true, head: false },
  );
  let wantKey = untrack(() => place?.key);
  let last: Pointed | undefined;
  /** The reader follows the mouse, so the next arrow starts from there. */
  let byMouse = false;

  const time = () => (at.live ? clock.now() : at.time);
  function pointedAt(index: number, t: number, head: boolean): Pointed | undefined {
    const row = source.row(index);
    if (!row) return undefined;
    const cells = source.cells(row);
    const cell = cellAt(cells, head ? clock.now() : t);
    return { index, channel: row.channel, head, cell, next: cell && cellAt(cells, cell.e) };
  }
  const here = () => pointedAt(at.row, time(), at.head);
  export const current = () => last ?? here();

  function describe(p: Pointed): string {
    const now = clock.now();
    const c = p.cell;
    if (p.head) return `${p.channel.name}, channel ${p.channel.number}${c?.p ? `, on now: ${c.p.t}` : ''}`;
    if (!c?.p) return `${p.channel.name}, no program information`;
    const when = c.e <= now ? 'over' : c.s <= now ? 'on now' : '';
    const planned = recordingWords(programs().recordState(p.channel.key, c.p));
    return [p.channel.name, c.p.t, c.p.sub, flagOf(c.p), whenOf(c, now, session.prefs.clock24), when, planned]
      .filter(Boolean)
      .join(', ');
  }
  function settleCursor(tell: boolean): void {
    if (!painter) return;
    if (at.live && !at.head) at.time = clock.now();
    const p = here();
    painter.point({ row: at.row, s: p?.cell?.s ?? -1, head: at.head });
    if (!p) return;
    painter.active?.setAttribute('aria-label', describe(p));
    if (tell || !last) onpoint((last = p));
  }
  function to(row: number, t: number, opts: { live?: boolean; head?: boolean; tell?: boolean } = {}): void {
    at.row = Math.max(0, Math.min(source.total - 1, row));
    at.head = opts.head ?? false;
    const p = pointedAt(at.row, t, at.head);
    const now = clock.now();
    at.live = opts.live ?? (!!p?.cell && p.cell.s <= now && now < p.cell.e);
    at.time = t;
    byMouse = false;
    settleCursor(opts.tell ?? true);
  }

  // ---- scrolling ----

  let moving: ReturnType<typeof setTimeout> | undefined;
  let was = { top: 0, left: 0, at: 0 };
  /** The hours are moving, this way: what arrives now is drawn a few rows at a time, like everything else. */
  let along = 0;
  const calm = () => look.lean || matchMedia('(prefers-reduced-motion: reduce)').matches;

  function scrolled(): void {
    if (!painter || !scroller) return;
    const now = performance.now();
    const { scrollTop: top, scrollLeft: left } = scroller;
    if (top === was.top && left === was.left) return; // our own first place, already drawn
    const ms = Math.max(4, now - was.at);
    const dy = Math.sign(top - was.top);
    const dx = Math.sign(left - was.left);
    const speed = Math.max(Math.abs(top - was.top) / box.h, Math.abs(left - was.left) / box.w) / ms;
    was = { top, left, at: now };
    painter.rushing = speed > 0.006; // six screens in a second
    painter.lean = look.lean;
    painter.moved(top, left);
    along = dy ? 0 : dx;
    const w = painter.paint(dy, dx);
    source.look({ ...w, dx, dy, rushing: painter.rushing });
    said(w.t0);
    clearTimeout(moving);
    // A weak screen has longer between two steps: that is not the end of the scrolling.
    moving = setTimeout(
      () => {
        along = 0;
        if (painter) source.look({ ...painter.rest(), dx, dy });
      },
      Math.min(450, Math.max(120, ms * 4)),
    );
  }
  function said(t0: number): void {
    const e = floorHalf(t0 + 60);
    if (e !== edge) edge = e;
    const h = Math.abs(t0 - homeAt(clock.now())) < 90;
    if (h !== home) home = h;
  }

  /**
   * On its way there, from where and since when. It is moved here and not by the browser: when listings arrive the hours
   * move under it, and the browser's own would stop at once, or go on from where it was.
   */
  let gliding: { x0: number; y0: number; x: number; y: number; since: number; frame: number } | undefined;
  function halt(): void {
    if (gliding) cancelAnimationFrame(gliding.frame);
    gliding = undefined;
  }
  function onward(now: number): void {
    const g = gliding;
    if (!g || !scroller) return;
    const left = Math.max(0, 1 - Math.max(0, now - g.since) / 450) ** 2;
    scroller.scrollTo({ left: g.x + (g.x0 - g.x) * left, top: g.y + (g.y0 - g.y) * left, behavior: 'instant' });
    if (left) g.frame = requestAnimationFrame(onward);
    else gliding = undefined;
  }
  /** Goes there smoothly when it is near; from far away it lands close by first. */
  function glide(left: number, top?: number, behavior: ScrollBehavior = calm() ? 'instant' : 'smooth'): void {
    if (!scroller) return;
    halt();
    const x = Math.max(0, Math.min(left, scroller.scrollWidth - box.w));
    const y = Math.max(0, Math.min(top ?? scroller.scrollTop, scroller.scrollHeight - box.h));
    if (behavior !== 'smooth') return scroller.scrollTo({ left: x, top: y, behavior: 'instant' });
    let x0 = scroller.scrollLeft;
    if (Math.abs(x - x0) > box.w * 1.4) x0 = x - Math.sign(x - x0) * box.w * 0.35;
    gliding = { x0, y0: scroller.scrollTop, x, y, since: performance.now(), frame: requestAnimationFrame(onward) };
  }
  const seen = () => {
    if (scroller) painter!.moved(scroller.scrollTop, scroller.scrollLeft); // in the middle of a glide
    return painter!.window();
  };
  function reveal(sideways: boolean): void {
    if (!painter || !scroller) return;
    const m = painter.metrics;
    const h = box.h - m.ruler;
    const y = at.row * m.row;
    const margin = Math.min(m.row, Math.max(0, (h - m.row) / 2));
    let top = scroller.scrollTop;
    if (y - margin < top) top = Math.floor((y - margin) / m.row) * m.row;
    else if (y + m.row + margin > top + h) top = Math.ceil((y + m.row + margin - h) / m.row) * m.row;
    let left = scroller.scrollLeft;
    const p = here();
    const { t0, t1 } = seen();
    if (sideways && at.live && !at.head) {
      const h0 = homeAt(clock.now());
      if (t0 > h0 || t1 < h0 + HOUR) left = painter.x(h0);
    } else if (sideways && p?.cell && !at.head) {
      const { s, e } = p.cell;
      const room = Math.min(e - s, HOUR);
      if (s < t0) left = painter.x(Math.max(floorHalf(s), e - (t1 - t0)));
      else if (s + room > t1) left = painter.x(floorHalf(Math.min(s, s + room - (t1 - t0) + 2 * HALF)));
    }
    if (Math.abs(top - scroller.scrollTop) > 1 || Math.abs(left - scroller.scrollLeft) > 1)
      glide(left, top, scrollMode());
  }

  // ---- what the keys do ----

  function fromMouse(): void {
    if (!byMouse || !last) return;
    byMouse = false;
    at.row = last.index;
    at.head = last.head;
    if (last.cell) {
      at.live = last.cell.s <= clock.now() && clock.now() < last.cell.e;
      at.time = Math.max(last.cell.s, seen().t0);
    }
  }
  function step(dir: Dir): boolean {
    if (!source.total) return false;
    fromMouse();
    const now = clock.now();
    if (dir === 'up' || dir === 'down') {
      const next = at.row + (dir === 'down' ? 1 : -1);
      if (next < 0) return onup?.() ?? false;
      if (next >= source.total) return true;
      to(next, time(), { live: at.live, head: at.head });
      reveal(false);
      return true;
    }
    const p = here();
    if (at.head) {
      if (dir === 'left') return onleft ? (onleft(), true) : false;
      to(at.row, seen().t0 <= now && now < seen().t1 ? now : seen().t0 + 60);
      return true;
    }
    if (!p?.cell) return true;
    if (dir === 'right') {
      if (p.cell.e < source.extent.to) to(at.row, p.cell.e);
    } else {
      const on = p.cell.s <= now && now < p.cell.e;
      // Before what is on now there is nothing to watch unless the channel can be played back.
      const back = !look.remote && !!p.channel.catchup;
      if (p.cell.bare || p.cell.s <= source.extent.from || (on && !back))
        to(at.row, time(), { head: true, live: at.live });
      else to(at.row, p.cell.s - 1);
    }
    reveal(true);
    return true;
  }

  export function goTo(t: number): void {
    if (!painter) return;
    glide(painter.x(t));
    const now = clock.now();
    to(at.row, t <= now && now < t + 2 * HOUR ? now : t + 60, { head: at.head });
  }
  export function goNow(): void {
    if (!painter) return;
    glide(painter.x(homeAt(clock.now())));
    to(at.row, clock.now(), { live: true, head: at.head });
  }
  export function page(by: number): void {
    if (!painter || !scroller) return;
    fromMouse();
    const m = painter.metrics;
    const n = Math.max(1, Math.floor((box.h - m.ruler) / m.row) - 1);
    glide(scroller.scrollLeft, scroller.scrollTop + by * n * m.row, scrollMode());
    to(at.row + by * n, time(), { live: at.live, head: at.head });
  }
  export function show(index: number, middle = false): void {
    if (!painter || !scroller) return;
    const m = painter.metrics;
    if (middle) scroller.scrollTop = Math.max(0, Math.round(index - (box.h - m.ruler) / m.row / 2) * m.row);
    to(index, time(), { live: at.live });
    reveal(false);
  }
  export function focus(): void {
    scroller?.focus({ preventScroll: true });
  }
  export function where(): Place {
    const p = here();
    return {
      top: scroller?.scrollTop ?? 0,
      left: home || !painter ? undefined : seen().t0,
      index: at.row,
      key: p?.channel.key,
      time: at.time,
      live: at.live,
      head: at.head,
    };
  }

  const host = {
    move: (dir: Dir) => step(dir),
    enter: (dir: Dir) => {
      focus();
      // Coming in from the scopes: the channel column is next to them.
      const { row0, row1 } = seen();
      if (dir === 'down' || at.row < row0 || at.row >= row1) to(row0, time(), { live: at.live, head: at.head });
      else settleCursor(true);
      return true;
    },
  };

  /** Letters are a filter, except the ones that do something alone: those wait a moment for a second letter. */
  const ALONE = /^[bfhnrtvi]$/;
  let typed: { key: string; timer: ReturnType<typeof setTimeout> } | undefined;
  function keydown(e: KeyboardEvent): void {
    if (e.key === 'Enter' && !look.remote && !e.shiftKey) {
      e.preventDefault();
      if (!e.repeat) press();
      return;
    }
    if (!ontype || look.remote || e.ctrlKey || e.metaKey || e.altKey || !/^[a-z]$/i.test(e.key)) return;
    e.preventDefault();
    const key = e.key.toLowerCase();
    if (typed) {
      clearTimeout(typed.timer);
      const text = typed.key + key;
      typed = undefined;
      ontype(text);
    } else if (ALONE.test(key) && !e.shiftKey) {
      typed = {
        key,
        timer: setTimeout(() => {
          typed = undefined;
          keys.press(key);
        }, 220),
      };
    } else ontype(e.key);
  }
  function press(): void {
    const p = current();
    if (p) onopen(p);
  }

  // ---- the mouse ----

  let hot = '';
  let dwell: ReturnType<typeof setTimeout> | undefined;
  let pressed: Pointed | undefined;
  const under = (e: { target: EventTarget | null; clientX: number }): Pointed | undefined => {
    const hit = painter?.under(e.target, e.clientX - box.left);
    if (!hit) return undefined;
    return pointedAt(hit.row, hit.cell?.s ?? clock.now(), hit.head);
  };
  function moved(e: PointerEvent): void {
    if (drag) return pull(e);
    if (e.pointerType !== 'mouse' || (!e.movementX && !e.movementY)) return; // the grid moved, not the mouse
    const p = under(e);
    const key = p ? `${p.channel.key}/${p.head ? '' : p.cell?.s}` : '';
    if (key === hot) return;
    hot = key;
    clearTimeout(dwell);
    painter?.hover(p ? p.index : -1, !!p?.head);
    if (!p) return;
    // On the way down to the buttons of the reader the boxes in between do not count.
    const leaving = e.movementY > 0 && e.movementY > Math.abs(e.movementX) * 0.5;
    dwell = setTimeout(
      () => {
        byMouse = true;
        onpoint((last = p));
      },
      leaving ? 140 : 45,
    );
  }
  function clicked(e: MouseEvent): void {
    if (dragged) {
      dragged = false;
      return;
    }
    if (e.detail === 0 && e.target === scroller) return press(); // OK on a remote
    const p = under(e);
    if (!p) return;
    clearTimeout(dwell);
    if ((e.target as Element).closest('.fav')) return onstar(p.channel);
    to(p.index, p.cell ? Math.max(p.cell.s, seen().t0) : time(), { head: p.head });
    onopen(p);
  }

  // Pulling the grid with the mouse. Fingers and trackpads scroll by themselves.
  let drag: { id: number; x: number; y: number; left: number; top: number; on: boolean } | undefined;
  let dragged = false;
  let trail: { x: number; y: number; t: number }[] = [];
  let coast = 0;
  function down(e: PointerEvent): void {
    cancelAnimationFrame(coast);
    pressed = under(e);
    dragged = false;
    if (e.pointerType !== 'mouse' || e.button !== 0 || !scroller || (e.target as Element).closest('.fav')) return;
    drag = {
      id: e.pointerId,
      x: e.clientX,
      y: e.clientY,
      left: scroller.scrollLeft,
      top: scroller.scrollTop,
      on: false,
    };
    trail = [];
  }
  function pull(e: PointerEvent): void {
    if (!drag || !scroller || e.pointerId !== drag.id) return;
    const dx = e.clientX - drag.x;
    const dy = e.clientY - drag.y;
    if (!drag.on) {
      if (Math.hypot(dx, dy) < 6) return;
      drag.on = true;
      scroller.setPointerCapture(e.pointerId);
      scroller.classList.add('pulled');
    }
    scroller.scrollTo({ left: drag.left - dx, top: drag.top - dy, behavior: 'instant' });
    trail = [...trail.filter((p) => e.timeStamp - p.t < 90), { x: e.clientX, y: e.clientY, t: e.timeStamp }];
  }
  function up(e: PointerEvent): void {
    if (!drag || e.pointerId !== drag.id) return;
    const on = drag.on;
    drag = undefined;
    if (!on || !scroller) return;
    dragged = true;
    scroller.classList.remove('pulled');
    const a = trail[0];
    const b = trail[trail.length - 1];
    if (!a || !b || b.t - a.t < 12 || e.timeStamp - b.t > 60 || calm()) return;
    let vx = (a.x - b.x) / (b.t - a.t);
    let vy = (a.y - b.y) / (b.t - a.t);
    let then = performance.now();
    const roll = (now: number) => {
      const ms = Math.min(40, now - then);
      then = now;
      scroller?.scrollBy({ left: vx * ms, top: vy * ms, behavior: 'instant' });
      const slow = Math.exp(-ms / 260);
      vx *= slow;
      vy *= slow;
      if (Math.hypot(vx, vy) > 0.03) coast = requestAnimationFrame(roll);
    };
    coast = requestAnimationFrame(roll);
  }
  /** Over the hours a wheel moves through the hours. */
  const wheelTime = (el: Element) => {
    const turn = (e: Event) => {
      const w = e as WheelEvent;
      if (!scroller || Math.abs(w.deltaX) > Math.abs(w.deltaY) || w.shiftKey || w.ctrlKey) return;
      w.preventDefault();
      scroller.scrollBy({ left: w.deltaY * (w.deltaMode ? 24 : 1), behavior: 'instant' });
    };
    el.addEventListener('wheel', turn, { passive: false });
    return () => el.removeEventListener('wheel', turn);
  };

  // ---- the life of it ----

  const metrics = (): Metrics => {
    const r = rem();
    return {
      head: Math.round(size.head * r),
      row: Math.round(size.row * r),
      minute: size.minute * r,
      ruler: Math.round(2 * r),
      // About a letter of the cell role (styles/tokens.css), which is larger across the room. It decides what is cut
      // with an ellipsis, so a guess that is too small lets a title run into the next box.
      letter: (look.tv ? 0.65 : 0.47) * r,
    };
  };
  let placed = false;
  let fitted = '';
  /** Fits the grid into the room there is, and draws it when that changed. Returns whether it did. */
  function fit(): boolean {
    if (!painter || !scroller) return false;
    // Asked from several sides while a page is built; only a change is worth a layout.
    const m = metrics();
    const [w, h] = [scroller.clientWidth, scroller.clientHeight];
    const now = [w, h, m.head, m.row, m.minute, source.scope, source.q].join();
    if (now === fitted) return false;
    fitted = now;
    const r = scroller.getBoundingClientRect();
    const t0 = placed ? painter.window().t0 : undefined;
    const row = placed ? scroller.scrollTop / painter.metrics.row : 0;
    const same = placed && m.row === painter.metrics.row && m.minute === painter.metrics.minute;
    box = { left: r.left, top: r.top, w, h };
    painter.measure(m, box.w, box.h);
    if (!box.h) return false;
    if (!placed) {
      placed = true;
      scroller.scrollLeft = painter.x(place?.left ?? homeAt(clock.now()));
      scroller.scrollTop = place?.top ?? 0;
    } else if (!same) {
      scroller.scrollLeft = painter.x(t0!);
      scroller.scrollTop = row * m.row;
    }
    was = { top: scroller.scrollTop, left: scroller.scrollLeft, at: 0 };
    painter.moved(was.top, was.left);
    painter.tick(clock.now());
    said(draw().t0);
    return true;
  }
  function draw() {
    const w = painter!.paint(0, along);
    source.look({ ...w, dx: along, dy: 0 });
    return w;
  }

  let idleSince = 0;
  onMount(() => {
    const p = (painter = new Painter(
      { scroller: scroller!, canvas: canvas!, ruler: ruler!, heads: heads!, rows: rows!, line: line!, tag: tag! },
      {
        star: (c) => marks.fav(c),
        record: (c, p) => programs().recordState(c, p),
        bell: (c, s) => programs().reminded(c, s),
        say: () => {
          const c = here();
          return c ? describe(c) : '';
        },
      },
    ));
    p.h24 = session.prefs.clock24;
    p.lean = look.lean;
    const awake = () => (idleSince = performance.now());
    awake();
    const sized = new ResizeObserver(fit);
    sized.observe(scroller!);
    // The line moves a pixel every ten seconds. At the half hour the grid moves on with it, unless somebody is using it.
    const beat = setInterval(() => {
      if (!painter || document.hidden) return;
      const now = clock.now();
      const stood = home;
      painter.tick(now);
      if (at.live && !at.head) settleCursor(!byMouse);
      if (stood && performance.now() - idleSince > 15_000 && Math.abs(seen().t0 - homeAt(now)) > 60)
        glide(painter.x(homeAt(now)));
      else said(seen().t0);
    }, 10_000);
    for (const name of ['pointermove', 'keydown', 'wheel', 'touchstart'] as const)
      scroller!.addEventListener(name, awake, { passive: true });
    for (const name of ['pointerdown', 'wheel', 'touchstart'] as const)
      scroller!.addEventListener(name, halt, { passive: true });
    const off = keys.bind('global', {
      menu: () => {
        const c = current();
        if (document.activeElement !== scroller || !c) return false;
        menu.open(items(c), { at: painter?.active ?? scroller!, title: titleOf(c) });
      },
    });
    return () => {
      off();
      clearInterval(beat);
      clearTimeout(moving);
      clearTimeout(dwell);
      clearTimeout(typed?.timer);
      cancelAnimationFrame(coast);
      halt();
      sized.disconnect();
      p.destroy();
      painter = undefined;
    };
  });
  const titleOf = (p: Pointed) => (p.head || !p.cell?.p ? p.channel.name : p.cell.p.t);

  // Another list: from its top, at the same time of day.
  let shown: GuideSource | undefined;
  $effect(() => {
    const s = source;
    untrack(() => {
      if (!painter) return;
      s.watched = true;
      const other = !!shown && shown !== s;
      const t0 = other ? seen().t0 : 0; // before the hours are counted from another start
      painter.use(s);
      if (other) {
        halt();
        scroller!.scrollTop = 0;
        scroller!.scrollLeft = painter.x(t0);
        at.row = 0;
        at.head = false;
        last = undefined;
        wantKey = undefined;
      }
      shown = s;
      drawn = s.change;
      begin = s.extent.from;
      const had = s.ready;
      if (had) land();
      if (!fit() && box.h) draw();
      if (had) settle();
    });
    return () => s.rest();
  });
  $effect(() => {
    void size.row;
    void size.head;
    void size.minute;
    void rem();
    untrack(() => void fit());
  });
  // Something arrived.
  let begin = 0;
  let drawn = -1;
  $effect(() => {
    const change = source.change;
    const from = source.extent.from;
    void source.total;
    untrack(() => {
      if (!painter || !scroller || !box.h || (change === drawn && from === begin)) return;
      drawn = change;
      const moved = begin && begin !== from ? from - begin : 0;
      begin = from;
      painter.fit();
      if (moved) {
        const by = (moved / 60) * painter.metrics.minute;
        scroller.scrollLeft -= by;
        if (gliding) gliding = { ...gliding, x0: gliding.x0 - by, x: gliding.x - by };
        painter.moved(scroller.scrollTop, scroller.scrollLeft);
        painter.measure(painter.metrics, box.w, box.h);
        painter.tick(clock.now());
      }
      if (source.ready) land();
      draw();
      if (source.ready) settle();
    });
  });
  /** The box the keyboard is on, among rows that have just come. */
  function land(): void {
    if (wantKey) {
      const i = source.indexOf(wantKey);
      if (i >= 0) at.row = i; // the list changed while nobody looked
      wantKey = undefined;
    }
    if (at.row >= source.total) at.row = Math.max(0, source.total - 1);
  }
  /** What is said of the ring's box is said anew when its listing comes, or is another one now. */
  function settle(): void {
    if (byMouse) hot = ''; // and of the mouse's at its next move
    const p = here();
    settleCursor(!last || (!byMouse && (last.channel.key !== p?.channel.key || last.cell?.p !== p.cell?.p)));
  }
  // A star, a recording or a reminder changed: here at once, or on another screen. What the rows brought themselves is drawn with them.
  let marked = untrack(() => `${programs().marks} ${marks.stars}`);
  $effect(() => {
    const now = `${programs().marks} ${marks.stars}`;
    const h24 = session.prefs.clock24;
    untrack(() => {
      if (!painter || (now === marked && painter.h24 === h24)) return;
      marked = now;
      const other = painter.h24 !== h24;
      painter.h24 = h24;
      painter.again();
      if (other) {
        painter.measure(painter.metrics, box.w, box.h);
        painter.tick(clock.now());
      }
      if (box.h) draw();
      // The box the ring is on may stand where it stood: what is said of it is said anew.
      const p = here();
      if (p) painter.active?.setAttribute('aria-label', describe(p));
    });
  });

  const provider = contextMenu(
    () => {
      const p = pressed ?? current();
      return p ? items(p) : [];
    },
    () => {
      const p = pressed ?? current();
      return p ? titleOf(p) : '';
    },
  );
</script>

<div
  bind:this={scroller}
  class={['grid', { narrow: size.head < 14 }]}
  role="grid"
  tabindex="0"
  aria-label="Guide"
  aria-rowcount={source.total}
  aria-busy={!source.ready}
  data-nav="grid"
  data-fk="guide"
  data-autofocus
  data-fixed
  style:--head="{size.head}rem"
  style:--high="{size.row}rem"
  onscroll={scrolled}
  onkeydown={keydown}
  onclick={clicked}
  onpointerdown={down}
  onpointermove={moved}
  onpointerup={up}
  onpointercancel={up}
  onpointerleave={() => (clearTimeout(dwell), (hot = ''), painter?.hover(-1, false))}
  {@attach navHost(host)}
  {@attach provider}
>
  <div bind:this={canvas} class="canvas">
    <div bind:this={ruler} class="ruler" role="presentation" {@attach wheelTime}>
      <span class="corner t-small cut">{corner}</span>
      <span bind:this={tag} class="tag t-small num">&nbsp;</span>
    </div>
    <div bind:this={heads} class="heads"></div>
    <div bind:this={rows} class="rows" role="rowgroup"></div>
    <div bind:this={line} class="line"></div>
  </div>
</div>

<style>
  .grid {
    position: relative;
    height: 100%;
    overflow: auto;
    overscroll-behavior: contain;
    outline: none !important;
    contain: strict;
    scrollbar-width: thin;
    user-select: none;
    -webkit-touch-callout: none;
  }
  .grid:global(.pulled) {
    cursor: grabbing;
  }
  .canvas {
    position: relative;
    min-height: 100%;
  }

  .ruler {
    position: sticky;
    top: 0;
    z-index: 4;
    height: 2rem;
    background: var(--glass-0);
  }
  .corner {
    position: sticky;
    left: 0;
    z-index: 2;
    display: block;
    width: var(--head);
    height: 2rem;
    padding: 0.5rem var(--s12) 0 var(--inset, 0.75rem);
    background: var(--glass-0);
    color: var(--ink-3);
  }
  .ruler :global(.tick) {
    position: absolute;
    top: 0.5rem;
    padding-left: 0.5rem;
    color: var(--ink-2);
    font-size: var(--t-cell);
    line-height: var(--t-cell-l);
    font-stretch: var(--t-cell-w);
    font-weight: var(--t-cell-wt);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .ruler :global(.tick::before) {
    content: '';
    position: absolute;
    left: -1px;
    top: 0.0625rem;
    height: 1.5rem;
    border-left: 1px solid var(--line-1);
  }
  .ruler :global(.under) {
    opacity: 0; /* the time of now stands there */
  }
  .ruler :global(.day) {
    color: var(--ink-1);
    font-weight: var(--t-button-wt);
  }
  /* The time, where the line begins. */
  .tag {
    position: absolute;
    top: 0.375rem;
    z-index: 1;
    padding: 0.125rem 0.375rem;
    margin-left: -1.75rem;
    min-width: 3.5rem;
    text-align: center;
    border-radius: var(--cell);
    background: var(--lamp);
    color: var(--on-lamp);
    font-weight: var(--t-button-wt);
    white-space: nowrap;
  }

  .rows {
    position: absolute;
    top: 2rem;
    width: 0;
  }
  .line {
    position: absolute;
    z-index: 2;
    top: 2rem;
    bottom: 0;
    width: 2px;
    margin-left: -1px;
    background: var(--lamp);
    pointer-events: none;
  }

  /* The channels: one column that stays, whatever the hours do. */
  .heads {
    position: sticky;
    left: 0;
    z-index: 3;
    width: var(--head);
    height: 0;
  }
  .heads :global {
    .head {
      background: var(--glass-0);
      position: absolute;
      left: 0;
      right: 0;
      display: flex;
      align-items: center;
      gap: 0.5rem;
      height: var(--high);
      padding: 0 0.375rem 0 var(--inset, 0.75rem);
      contain: layout style;
      cursor: pointer;
    }
    .number {
      flex: none;
      width: 2.25em; /* four digits, at whatever size a number has here */
      color: var(--ink-3);
      font-size: var(--t-cell);
      line-height: 1;
      font-stretch: var(--t-cell-w);
      font-weight: var(--t-cell-wt);
      font-variant-numeric: tabular-nums;
      text-align: right;
    }
    .plate {
      position: relative;
      flex: none;
      display: grid;
      place-items: center;
      width: 3.25rem;
      height: 2.03125rem;
      border-radius: 8px;
      corner-shape: squircle;
      background: var(--glass-1);
    }
    .light {
      background: var(--plate-light);
      color: var(--plate-light-ink);
    }
    .dark {
      background: var(--plate-dark);
      color: var(--plate-dark-ink);
    }
    .drawn {
      background: var(--lit);
      color: var(--ink-1);
    }
    .plate img {
      position: absolute;
      inset: 12%;
      width: 76%;
      height: 76%;
      object-fit: contain;
      color: transparent;
    }
    .short {
      font-size: 0.75rem; /* tokens-ok: drawn like a logo, sized to its plate */
      font-size: min(0.94rem, calc(3.64rem / var(--n))); /* tokens-ok */
      line-height: 1;
      font-weight: 660;
      font-stretch: 118%;
      letter-spacing: -0.02em;
      white-space: nowrap;
    }
    .name {
      flex: 1;
      min-width: 0;
      font-size: var(--t-cell);
      line-height: var(--t-cell-l);
      font-stretch: var(--t-cell-w);
      font-weight: var(--t-cell-wt);
      overflow-wrap: break-word;
    }
    .name.long {
      display: -webkit-box;
      -webkit-box-orient: vertical;
      -webkit-line-clamp: 2;
      line-clamp: 2;
      overflow: hidden;
    }
    .i {
      display: block;
      width: 1.125rem;
      height: 1.125rem;
      fill: none;
      stroke: currentColor;
      stroke-width: 1.75;
      stroke-linejoin: round;
    }
    .i .f {
      fill: currentColor;
      stroke: none;
    }
    .mine {
      flex: none;
      color: var(--ink-2);
    }
    .mine .i {
      width: 0.9375rem;
      height: 0.9375rem;
    }
    /* Lies over the end of the name of the row under the mouse. */
    .fav {
      position: absolute;
      right: 0.125rem;
      display: grid;
      place-items: center;
      width: 2rem;
      height: 2rem;
      border-radius: var(--round);
      background: var(--glass-0);
      color: var(--ink-2);
    }
    .fav:hover {
      background: var(--glass-2);
      color: var(--ink-1);
    }
    .fav .starOn,
    .starred .star {
      display: none;
    }
    .starred .starOn {
      display: block;
    }
    .go {
      position: absolute;
      inset: 0;
      display: grid;
      place-items: center;
      border-radius: inherit;
      background: var(--over);
      color: var(--over-ink);
    }
    .go .i {
      width: 1.25rem;
      height: 1.25rem;
    }
  }

  .rows :global {
    .row {
      position: absolute;
      left: 0;
      display: flex;
      align-items: stretch;
      gap: 2px;
      height: var(--high);
      padding: 1px 0;
      contain: size layout style;
    }
    .coming {
      background: linear-gradient(var(--glass-1), var(--glass-1)) 0 1px / 100% calc(100% - 2px) no-repeat;
    }

    /* A program. */
    .box {
      flex: none;
      border-radius: var(--cell);
      background: var(--glass-2);
      color: var(--ink-1);
      cursor: pointer;
    }
    /* One block with one or two lines, so there is one thing to lay out and at most one to clip. */
    .in {
      padding: calc((var(--high) - 2px - var(--t-cell-l)) / 2) 0.5rem 0;
      font-size: var(--t-cell);
      line-height: var(--t-cell-l);
      font-stretch: var(--t-cell-w);
      font-weight: var(--t-small-wt); /* the second line is lighter than the title above it */
      white-space: pre;
    }
    .two .in {
      padding-top: calc((var(--high) - 2px - 2 * var(--t-cell-l)) / 2);
    }
    .long .in {
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .tiny .in {
      visibility: hidden;
    }
    .title {
      font-weight: var(--t-cell-wt);
    }
    .sub {
      color: var(--ink-2);
    }
    /* What kind it is, where the box does not say so itself; and the lamp, when it is recorded. */
    .kind .title::before,
    .keeps .title::before {
      content: '';
      display: inline-block;
      width: 0.375rem;
      height: 0.375rem;
      margin-right: 0.375rem;
      vertical-align: 0.0625rem;
      background: var(--mark);
    }
    .keeps .title::before {
      width: 0.5625rem;
      height: 0.5625rem;
      vertical-align: -0.03125rem;
      border-radius: 50%;
      background: var(--lamp);
    }
    /* To come: a ring. Lost its time: the sign of something to decide. */
    .due .title::before {
      background: none;
      box-shadow: inset 0 0 0 2px var(--lamp);
    }
    .clash .title::before {
      border-radius: 0;
      background: var(--warn);
      clip-path: polygon(50% 0, 100% 100%, 0 100%);
    }
    .bellOn {
      display: none;
      width: 0.875rem;
      height: 0.875rem;
      margin-right: 0.3125rem;
      vertical-align: -0.125rem;
      fill: currentColor;
      stroke: currentColor;
      stroke-width: 1.5;
    }
    .told .bellOn {
      display: inline-block;
    }

    .on {
      background: linear-gradient(90deg, var(--lit) var(--gone), var(--wash) var(--gone));
    }
    .past,
    .none {
      background: var(--glass-1);
      color: var(--ink-3);
    }
    .past .sub {
      color: inherit;
    }
    .at {
      background: var(--lit);
      color: var(--ink-1);
    }
    .at .sub {
      color: var(--ink-2);
    }
  }
  /* While the hours move, long titles stay in sight without waiting for us. */
  .grid:global(.sideways) .rows :global(.held .in) {
    position: sticky;
    left: var(--head);
    width: fit-content;
    max-width: 100%;
  }

  .narrow .heads :global(.number) {
    display: none; /* the name needs the room more */
  }

  /* The ring is on the box, not around the whole grid. */
  .grid:focus-visible :global(.at),
  :global([data-remote]) .grid:focus :global(.at) {
    outline: var(--focus) solid var(--ink-1);
    outline-offset: calc(-1 * var(--focus));
  }
  .heads :global(.head.at) {
    border-radius: var(--round);
  }
  @media (hover: hover) {
    .rows :global(.box:hover) {
      background: var(--lit);
    }
    .rows :global(.none:hover) {
      background: var(--glass-2);
    }
  }
</style>
