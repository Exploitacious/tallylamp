/** Calls with a button's name now and every time it changes: "Pause" becomes "Play" under the same finger. */
export function named(el: Element, say: (name: string) => void): () => void {
  const read = () => say(el.getAttribute('aria-label') ?? '');
  const watch = new MutationObserver(read);
  watch.observe(el, { attributeFilter: ['aria-label'] });
  read();
  return () => watch.disconnect();
}
