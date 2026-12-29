import { tick } from 'svelte';
import { focusables } from '../../lib/focus';
import { router } from '../../router';

/** How long the place stays lit, and a control that is still on its way may take the focus over from it. */
const LIT = 2400;
/** Each press of a hit is landed once: a tab or a list drawn anew afterwards must not take the focus back. */
const landed = new WeakSet<object>();
/** What is still running for a place that was landed on. */
const running = new WeakMap<HTMLElement, () => void>();

/** Its own first control, or itself when it is one. */
const control = (node: HTMLElement): HTMLElement | undefined =>
  node.matches('a[href],button:not(:disabled),input:not(:disabled)') ? node : focusables(node)[0];

/** The search leads somewhere else now, or has only just been used again: the mark comes off. */
function leave(node: HTMLElement): void {
  running.get(node)?.();
  running.delete(node);
  delete node.dataset.found;
  delete node.dataset.lit;
}

function land(node: HTMLElement, at: string): void {
  let over = false;
  let watch: MutationObserver | undefined;
  const stand = (to: HTMLElement) => {
    // What is small is centered whole, so that its name is in sight with it; of what is tall, the control. What is only read and
    // taller than the window has none: it starts at its heading, under the bar.
    const above =
      parseFloat(getComputedStyle(node).scrollMarginTop || '0') +
      (parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop) || 0);
    const read = to === node && node.offsetHeight > innerHeight - 2 * above;
    (node.offsetHeight < innerHeight / 2 ? node : to).scrollIntoView({
      block: read ? 'start' : 'center',
      behavior: 'instant',
    });
    to.focus({ preventScroll: true });
  };
  node.dataset.found = at;
  node.dataset.lit = '';
  const arrive = () => {
    if (over || !node.isConnected) return;
    const to = control(node);
    if (to) return stand(to);
    // Nothing in it to press, or not yet: it takes the focus itself, or a remote and a reader would be left behind.
    if (!node.hasAttribute('tabindex')) {
      node.tabIndex = -1;
      node.addEventListener('blur', () => node.removeAttribute('tabindex'), { once: true });
    }
    stand(node);
    watch = new MutationObserver(() => {
      const late = document.activeElement === node ? control(node) : undefined;
      if (!late) return;
      watch?.disconnect();
      stand(late);
    });
    watch.observe(node, { subtree: true, childList: true, attributes: true, attributeFilter: ['disabled'] });
  };
  void tick().then(() => {
    // The pad for a PIN that opened this page may still be on its way out: nothing behind it can take the focus, and it
    // hands the focus back to the hit as it goes. So come once it is gone.
    const sheet = document.querySelector('dialog[open]');
    if (sheet && !sheet.contains(node)) sheet.addEventListener('close', () => setTimeout(arrive), { once: true });
    else arrive();
  });
  const timer = setTimeout(() => {
    watch?.disconnect();
    delete node.dataset.lit;
  }, LIT);
  running.set(node, () => {
    over = true;
    clearTimeout(timer);
    watch?.disconnect();
  });
}

/**
 * For `{@attach}` on the place a hit of the settings search leads to: it is brought into sight, lit for a moment and given the
 * focus. `ids` are the settings it is the place of, separated by spaces: its own, and any that has no row of its own just now.
 *
 * It runs again with every navigation, and whenever `ids` change, which they do when what a row depends on arrives. So there is
 * nothing to clean up after it: what it started ends by itself, and a mark stays for as long as the same press holds.
 */
export const landing = (ids: string) => (node: HTMLElement) => {
  const match = router.match;
  const at = match?.name === 'settings' ? match.query.get('at') : null;
  if (!match || !at || !ids.split(' ').includes(at)) return leave(node);
  if (landed.has(match)) return;
  landed.add(match);
  leave(node);
  land(node, at);
};
