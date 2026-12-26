import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import type { Row } from '../api';
import { watchFocus } from '../focus/engine';
import CardShelf from './CardShelf.svelte';

const card = (title: string) => ({ key: `c:us:${title}`, kind: 'program', title, starts: 4_000_000_000 });
const rects = HTMLElement.prototype.getClientRects;
let stop: () => void;

beforeEach(() => {
  // Nothing is laid out here: everything counts as on screen.
  HTMLElement.prototype.getClientRects = () => [new DOMRect()] as unknown as DOMRectList;
  document.body.innerHTML = '<main></main>';
  stop = watchFocus();
});
afterEach(() => {
  stop();
  HTMLElement.prototype.getClientRects = rects;
});

describe('a card in focus that is taken off its shelf', () => {
  it('leaves the focus on another one, so that OK still does something', async () => {
    const main = document.querySelector('main')!;
    const row: Row = { id: 'on-for-you', title: 'On', shape: 'event', cards: ['one', 'two', 'three'].map(card) };
    const props = $state({ row, first: true });
    const shelf = mount(CardShelf, { target: main, props });
    flushSync();
    const at = (title: string) =>
      [...main.querySelectorAll<HTMLElement>('[data-item]')].find((e) => e.textContent?.includes(title))!;
    at('two').focus();
    props.row = { ...row, cards: [card('one'), card('three')] };
    flushSync();
    await tick();
    expect(document.activeElement?.matches('[data-item]')).toBe(true);
    expect(document.activeElement?.textContent).toMatch(/one|three/);
    void unmount(shelf);
  });
});
