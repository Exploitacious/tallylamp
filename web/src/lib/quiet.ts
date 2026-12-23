/**
 * Work for later: the code of what people are likely to open next. It waits until the first screen has long settled, stands back
 * while somebody presses something, and goes one piece at a time, each in a moment the browser has nothing else to do. Only code: what
 * a page shows is asked for when somebody goes there.
 */
const SETTLED = 4000;
const STILL = 1200;

export function whenQuiet(work: readonly (() => Promise<unknown>)[]): () => void {
  const left = [...work];
  let used = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const touched = () => (used = performance.now());
  const names = ['keydown', 'pointerdown', 'wheel', 'touchmove'] as const;
  for (const n of names) addEventListener(n, touched, { passive: true, capture: true });
  const stop = () => {
    clearTimeout(timer);
    left.length = 0;
    for (const n of names) removeEventListener(n, touched, { capture: true });
  };
  const idle = window.requestIdleCallback ?? ((fn: () => void) => setTimeout(fn, 200));
  const next = () => {
    const wait = used + STILL - performance.now();
    if (wait > 0 || document.hidden) return void (timer = setTimeout(next, Math.max(wait, STILL)));
    idle(() => {
      const job = left.shift();
      if (!job) return stop();
      // What did not come is asked for again when it is needed.
      void job()
        .catch(() => undefined)
        .then(() => (timer = setTimeout(next, 30)));
    });
  };
  timer = setTimeout(next, SETTLED);
  return stop;
}

/** Runs once the next frame is on screen: what is seen first is drawn first. Returns what calls it off. */
export function afterFrame(fn: () => void): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const frame = requestAnimationFrame(() => (timer = setTimeout(fn)));
  return () => {
    cancelAnimationFrame(frame);
    clearTimeout(timer);
  };
}
