/**
 * Tooltips. One bubble for the whole app, drawn by `TipHost`. Attach it to anything with a short name:
 *   <button {@attach tip(() => 'Mute', 'm')}>
 * It waits half a second, follows the keyboard as well as the pointer, and never shows on touch.
 */
export interface Tip {
  text: string;
  key?: string | undefined;
  rect: DOMRect;
}

class Tips {
  now = $state.raw<Tip | null>(null);
  #timer: ReturnType<typeof setTimeout> | undefined;
  #warm = 0;

  show(el: Element, text: string, key: string | undefined, soon: boolean): void {
    clearTimeout(this.#timer);
    // Moving along a row of buttons: the second one answers at once.
    const wait = soon || Date.now() - this.#warm < 400 ? 60 : 500;
    this.#timer = setTimeout(() => {
      if (el.isConnected) this.now = { text, key, rect: el.getBoundingClientRect() };
    }, wait);
  }
  hide(): void {
    clearTimeout(this.#timer);
    if (!this.now) return;
    this.#warm = Date.now();
    // A button can lose focus because it is being removed, in the middle of an update that may not be disturbed.
    queueMicrotask(() => (this.now = null));
  }
}
export const tips = new Tips();

export function tip(text: () => string, key?: string) {
  return (el: Element) => {
    const over = (e: Event) => {
      if ((e as PointerEvent).pointerType === 'touch') return;
      tips.show(el, text(), key, false);
    };
    const focused = () => {
      if (el.matches(':focus-visible') && !document.documentElement.hasAttribute('data-remote'))
        tips.show(el, text(), key, true);
    };
    const hide = () => tips.hide();
    el.addEventListener('pointerenter', over);
    el.addEventListener('focus', focused);
    for (const name of ['pointerleave', 'pointerdown', 'blur', 'click']) el.addEventListener(name, hide);
    return () => {
      el.removeEventListener('pointerenter', over);
      el.removeEventListener('focus', focused);
      for (const name of ['pointerleave', 'pointerdown', 'blur', 'click']) el.removeEventListener(name, hide);
      hide();
    };
  };
}
