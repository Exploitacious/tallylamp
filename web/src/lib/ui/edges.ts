/**
 * A row that scrolls sideways fades where it goes on: a word cut in half reads as a mistake, a fading one as "there is
 * more". The two marks are what styles/base.css draws the fade by. What Tab reaches is brought whole into sight: the
 * browser leaves one that shows in part where it is, behind what stands beside the row.
 */
export function edges(row: HTMLElement): () => void {
  const look = () => {
    const more = row.scrollWidth - row.clientWidth;
    row.toggleAttribute('data-before', row.scrollLeft > 1);
    row.toggleAttribute('data-after', more - row.scrollLeft > 1);
  };
  // The row alone is moved: asked to scroll into view, the browser moves what stands around it too.
  const seen = (e: FocusEvent) => {
    const at = (e.target as Element).getBoundingClientRect();
    const box = row.getBoundingClientRect();
    const css = getComputedStyle(row);
    const before = at.left - box.left - parseFloat(css.paddingLeft);
    const after = at.right - box.right + parseFloat(css.paddingRight);
    if (before < 0) row.scrollLeft += before;
    else if (after > 0) row.scrollLeft += Math.min(after, before);
  };
  const watch = new ResizeObserver(look);
  watch.observe(row);
  for (const one of row.children) watch.observe(one);
  row.addEventListener('scroll', look, { passive: true });
  row.addEventListener('focusin', seen);
  return () => {
    watch.disconnect();
    row.removeEventListener('scroll', look);
    row.removeEventListener('focusin', seen);
  };
}
