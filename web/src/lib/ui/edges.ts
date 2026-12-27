/**
 * A row that scrolls sideways fades where it goes on: a word cut in half reads as a mistake, a fading one as "there is
 * more". The two marks are what styles/base.css draws the fade by.
 */
export function edges(row: HTMLElement): () => void {
  const look = () => {
    const more = row.scrollWidth - row.clientWidth;
    row.toggleAttribute('data-before', row.scrollLeft > 1);
    row.toggleAttribute('data-after', more - row.scrollLeft > 1);
  };
  const watch = new ResizeObserver(look);
  watch.observe(row);
  for (const one of row.children) watch.observe(one);
  row.addEventListener('scroll', look, { passive: true });
  return () => {
    watch.disconnect();
    row.removeEventListener('scroll', look);
  };
}
