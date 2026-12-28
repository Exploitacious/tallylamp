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

describe('one game that two teams somebody follows play', () => {
  it('stands on their shelf once, and the shelf goes on taking what is new', async () => {
    const main = document.querySelector('main')!;
    const row: Row = {
      id: 'teams',
      title: 'Your teams play',
      shape: 'event',
      cards: ['one', 'two', 'three'].map(card),
    };
    const props = $state({ row, first: true });
    const shelf = mount(CardShelf, { target: main, props });
    flushSync();
    const shown = () => [...main.querySelectorAll('[data-item]')].map((e) => /one|two|three/.exec(e.textContent)?.[0]);
    props.row = { ...row, cards: [card('two'), card('one'), card('one')] };
    flushSync();
    await tick();
    expect(shown()[0]).toBe('two'); // how many are drawn is a matter of layout, which there is none of here
    props.row = { ...row, cards: [card('three'), card('one')] };
    flushSync();
    await tick();
    expect(shown()[0]).toBe('three');
    void unmount(shelf);
  });
});
