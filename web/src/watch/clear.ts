/**
 * Where on a picture nothing of ours lies, for the captions. Whatever can be pressed over a picture says so with
 * `data-over-picture`, and is measured where it stands: a list of heights kept by hand forgot one control after another.
 */
export interface Box {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

/** Between a caption and a control, in px. */
const GAP = 4;
/** Captions are not squeezed narrower than this part of the picture to get past something at its side. */
const NARROW = 0.45;

/**
 * The room left on a picture of this size, as distances from its four edges. `over` is in the picture's own coordinates. The
 * largest thing goes first, and each takes the side that costs the captions the least room.
 */
export function clearOf(width: number, height: number, over: readonly Box[]): Box {
  let room: Box = { left: 0, top: 0, right: width, bottom: height };
  const size = (b: Box) => Math.max(0, b.right - b.left) * Math.max(0, b.bottom - b.top);
  for (const o of [...over].sort((a, b) => size(b) - size(a))) {
    if (o.right <= room.left || o.left >= room.right || o.bottom <= room.top || o.top >= room.bottom) continue;
    const cuts: Box[] = [
      { ...room, bottom: o.top - GAP },
      { ...room, top: o.bottom + GAP },
    ];
    for (const side of [
      { ...room, right: o.left - GAP },
      { ...room, left: o.right + GAP },
    ])
      if (side.right - side.left >= width * NARROW) cuts.push(side);
    room = cuts.reduce((best, c) => (size(c) > size(best) ? c : best));
  }
  return {
    left: Math.max(0, room.left),
    top: Math.max(0, room.top),
    right: Math.max(0, width - room.right),
    bottom: Math.max(0, height - room.bottom),
  };
}

/** Everything that lies over `picture` and can be seen, in the picture's coordinates. */
export function controlsOver(picture: Element): Box[] {
  const at = picture.getBoundingClientRect();
  const out: Box[] = [];
  for (const el of document.querySelectorAll<HTMLElement>('[data-over-picture]')) {
    if (!el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue;
    // A bar's shade reaches further than what can be pressed on it: its padding is not in the way.
    const r = el.getBoundingClientRect();
    const s = getComputedStyle(el);
    const box = {
      left: r.left + parseFloat(s.paddingLeft) - at.left,
      top: r.top + parseFloat(s.paddingTop) - at.top,
      right: r.right - parseFloat(s.paddingRight) - at.left,
      bottom: r.bottom - parseFloat(s.paddingBottom) - at.top,
    };
    if (box.right - box.left > 1 && box.bottom - box.top > 1) out.push(box);
  }
  return out;
}
