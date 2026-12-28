import { isRemote, nearest, recover, topLayer, where } from './engine';

/**
 * A remote has no pointer to find the focus again with. So whatever takes away what was pressed, a row that is removed, a
 * button that another replaces, hands the focus on here, on the page or in the open sheet, and no page has to remember to.
 * Not over the full picture, where the player decides what OK reaches.
 *
 * Importing it is all it takes, once however many do: the Library, where most of what goes away is, and the player's parts,
 * which every screen gets once it has settled. The first screen has nothing to take away, and does not carry this.
 */

/** What had focus last in a sheet. */
let had: { layer: Element; el: Element; at: { x: number; y: number } } | undefined;
document.addEventListener('focusin', (e) => {
  const el = e.target as Element;
  const layer = el.closest('[data-layer]');
  if (layer && layer !== el) had = { layer, el, at: where(el) };
});

let due = false;
new MutationObserver(() => {
  if (due || !isRemote() || document.documentElement.hasAttribute('data-picture')) return;
  due = true;
  // A frame on: after whoever removed it has had the chance to say where the focus goes.
  requestAnimationFrame(() => {
    due = false;
    const at = document.activeElement;
    if (at && at !== document.body) return;
    const layer = topLayer();
    if (layer === document.body) recover();
    else if (had?.layer === layer && !had.el.isConnected) nearest(layer, had.at);
  });
}).observe(document, { childList: true, subtree: true });
