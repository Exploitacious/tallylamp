/**
 * Nothing that can be pressed in an open sheet or menu lies under a notice, and the sheet stays where it is. The notices move
 * into the one that is open (NoticeHost.svelte); here they are put where they cover nothing: where they always are, if that
 * is clear of it, else beside it, else above it, else at the very top of the window, no lower than the first thing to press.
 * Where they do not all fit there, the newest is in sight whole and the others are scrolled to; one that does not fit by
 * itself shows its button, and without one its first words. For `{@attach}` on the dialog.
 */
export function noticesClear(sheet: HTMLElement): () => void {
  let box: HTMLElement | null = null;
  const place = () => {
    const here = sheet.querySelector<HTMLElement>(':scope > .notices');
    // Back where they were, they are as they always are. In another sheet, that one places them.
    if (!here && box && !box.closest('dialog')) box.removeAttribute('style');
    box = here;
    if (!box) return;
    box.removeAttribute('style');
    // Where it will stand once it has come in: how it slides or grows until then says nothing.
    const top = sheet.offsetTop;
    const left = sheet.offsetLeft;
    const at = box.getBoundingClientRect();
    if (!at.height || at.right <= left || at.left >= left + sheet.offsetWidth) return;
    if (at.bottom <= top || at.top >= top + sheet.offsetHeight) return;
    const room = left - at.left - 8;
    const rem = parseFloat(getComputedStyle(document.documentElement).fontSize);
    if (room >= 16 * rem) box.style.maxWidth = `${room}px`;
    else if (top >= at.height + 16) move(`auto auto ${innerHeight - top + 8}px ${at.left}px`, at.width);
    else {
      move(`max(4px, env(safe-area-inset-top, 0px)) auto auto ${at.left}px`, at.width);
      const most = Math.max(0, first() - 8);
      const last = box.lastElementChild as HTMLElement | null;
      const newest = last?.offsetHeight ?? most;
      box.style.maxHeight = `${at.height > most ? Math.min(most, newest) : most}px`;
      box.style.overflowY = 'auto';
      box.style.scrollbarWidth = 'none';
      // By where it stands and not by how long the box is: while a notice slides in, the box is longer than it will be.
      box.scrollTop = last?.querySelector('.act') ? box.scrollHeight : (last?.offsetTop ?? 0);
    }
  };
  /** Its width came from the two edges it stood between: it keeps it where it is given one. */
  const move = (inset: string, width: number) => {
    box!.style.inset = inset;
    box!.style.width = `${width}px`;
  };
  /** How far down the window it is to the first thing in it that can be pressed, or scrolled up to where it can. */
  const first = () => {
    const from = sheet.getBoundingClientRect().top - sheet.offsetTop;
    const scrolls = sheet.querySelector<HTMLElement>('.content') ?? sheet;
    const moves = scrolls.scrollHeight > scrolls.clientHeight + 1;
    let y = sheet.offsetTop + sheet.offsetHeight;
    for (const el of sheet.querySelectorAll('button, a[href], input, select, textarea, [tabindex="0"]')) {
      if (box!.contains(el)) continue;
      const of = moves && scrolls.contains(el) ? scrolls : el;
      y = Math.min(y, of.getBoundingClientRect().top - from);
    }
    return y;
  };
  const changed = new MutationObserver(place);
  changed.observe(sheet, { childList: true, subtree: true, characterData: true });
  // Its content comes in, and it is taller then.
  const sized = new ResizeObserver(place);
  sized.observe(sheet);
  addEventListener('resize', place);
  return () => {
    changed.disconnect();
    sized.disconnect();
    removeEventListener('resize', place);
    box?.removeAttribute('style');
  };
}
