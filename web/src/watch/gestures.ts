/**
 * Fingers and the mouse on the picture itself. A tap in the middle answers at once; at the sides it waits a moment, because it may be
 * the first half of a double tap. Pulling down carries the picture with the finger.
 */
export interface Touches {
  /** One tap of a finger. */
  tap(): void;
  /** Two taps, and every one that follows quickly, on the left or right third. */
  skip(side: -1 | 1): void;
  /** Two taps in the middle. */
  middle(): void;
  /** A finger that rests, until it is lifted. False when there is nothing to hold for. */
  hold(on: boolean): boolean;
  /** Pixels the picture was pulled down. */
  pull(px: number): void;
  /** Let go: far or fast enough to mean it, or not. */
  drop(meant: boolean): void;
  pinch(bigger: boolean): void;
  click(): void;
  doubleClick(): void;
  /** Turns of the wheel, up is positive. */
  wheel(by: number): void;
}

const HOLD = 450;
const DOUBLE = 280;
const RUN = 700;
const SLOP = 10;

export function touches(does: Touches) {
  return (el: HTMLElement) => {
    const down = new Map<number, { x: number; y: number }>();
    let start = { x: 0, y: 0, t: 0 };
    let mode: 'none' | 'maybe' | 'pull' | 'pinch' | 'held' = 'none';
    let spread = 0;
    let holding: ReturnType<typeof setTimeout> | undefined;
    let single: ReturnType<typeof setTimeout> | undefined;
    let last = { side: 0, t: -Infinity, run: false };

    const side = (x: number): -1 | 0 | 1 => {
      const r = el.getBoundingClientRect();
      const part = (x - r.left) / r.width;
      return part < 1 / 3 ? -1 : part > 2 / 3 ? 1 : 0;
    };
    const apart = () => {
      const [a, b] = [...down.values()];
      return a && b ? Math.hypot(a.x - b.x, a.y - b.y) : 0;
    };
    const release = () => {
      clearTimeout(holding);
      if (mode === 'held') does.hold(false);
      if (mode === 'pull') does.drop(false);
      mode = 'none';
    };

    const onDown = (e: PointerEvent) => {
      if (e.pointerType === 'mouse') return;
      el.setPointerCapture(e.pointerId);
      down.set(e.pointerId, { x: e.clientX, y: e.clientY });
      if (down.size === 2) {
        release();
        mode = 'pinch';
        spread = apart();
        return;
      }
      if (down.size > 2) return;
      start = { x: e.clientX, y: e.clientY, t: performance.now() };
      mode = 'maybe';
      holding = setTimeout(() => {
        if (mode === 'maybe' && does.hold(true)) mode = 'held';
      }, HOLD);
    };
    const onMove = (e: PointerEvent) => {
      const at = down.get(e.pointerId);
      if (!at) return;
      at.x = e.clientX;
      at.y = e.clientY;
      if (mode === 'pinch') return;
      const dx = e.clientX - start.x;
      const dy = e.clientY - start.y;
      if (mode === 'maybe' && Math.hypot(dx, dy) > SLOP) {
        clearTimeout(holding);
        mode = dy > Math.abs(dx) * 1.2 ? 'pull' : 'none';
      }
      if (mode === 'pull') does.pull(Math.max(0, dy));
    };
    const onUp = (e: PointerEvent) => {
      if (!down.has(e.pointerId)) return;
      const now = performance.now();
      if (mode === 'pinch') {
        const by = apart() / Math.max(1, spread);
        if (by > 1.15 || by < 0.87) does.pinch(by > 1);
        down.clear();
        mode = 'none';
        return;
      }
      down.delete(e.pointerId);
      clearTimeout(holding);
      if (mode === 'held') does.hold(false);
      else if (mode === 'pull') {
        const dy = e.clientY - start.y;
        does.drop(dy > 110 || (dy > 30 && dy / (now - start.t) > 0.7));
      } else if (mode === 'maybe') tapped(side(e.clientX), now);
      mode = 'none';
    };
    const tapped = (where: -1 | 0 | 1, now: number) => {
      clearTimeout(single);
      const quick = now - last.t < (last.run ? RUN : DOUBLE) && where === last.side;
      last = { side: where, t: now, run: quick };
      if (quick && where) return does.skip(where);
      if (quick) return does.middle();
      if (!where) return does.tap();
      single = setTimeout(() => does.tap(), DOUBLE);
    };
    const onCancel = (e: PointerEvent) => {
      down.delete(e.pointerId);
      release();
    };
    // The browser calls it a click for fingers too; ours were answered above.
    let finger = false;
    const onClick = (e: MouseEvent) => {
      finger = (e as PointerEvent).pointerType === 'touch' || (e as PointerEvent).pointerType === 'pen';
      if (!finger) does.click();
    };
    const onDouble = () => !finger && does.doubleClick();
    let turned = 0;
    const onWheel = (e: WheelEvent) => {
      if (e.ctrlKey || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return;
      e.preventDefault();
      turned += e.deltaY * (e.deltaMode === 1 ? 30 : 1);
      const steps = Math.trunc(turned / 40);
      if (!steps) return;
      turned -= steps * 40;
      does.wheel(-steps);
    };

    el.addEventListener('pointerdown', onDown);
    el.addEventListener('pointermove', onMove);
    el.addEventListener('pointerup', onUp);
    el.addEventListener('pointercancel', onCancel);
    el.addEventListener('click', onClick);
    el.addEventListener('dblclick', onDouble);
    el.addEventListener('wheel', onWheel, { passive: false });
    return () => {
      clearTimeout(holding);
      clearTimeout(single);
      el.removeEventListener('pointerdown', onDown);
      el.removeEventListener('pointermove', onMove);
      el.removeEventListener('pointerup', onUp);
      el.removeEventListener('pointercancel', onCancel);
      el.removeEventListener('click', onClick);
      el.removeEventListener('dblclick', onDouble);
      el.removeEventListener('wheel', onWheel);
    };
  };
}
