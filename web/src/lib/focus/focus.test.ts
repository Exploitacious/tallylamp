import { describe, expect, it } from 'vitest';
import { distance, recover, watchFocus } from './engine';
import './hand-on';
import { KEYMAP } from './keymap-all';
import { nameOf } from './keys';

const box = (x: number, y: number, w = 100, h = 50) => new DOMRect(x, y, w, h);
const press = (key: string, more: Partial<KeyboardEvent> = {}) =>
  nameOf({ key, keyCode: 0, ctrlKey: false, metaKey: false, shiftKey: false, altKey: false, ...more });

describe('distance', () => {
  it('is infinite the wrong way', () => {
    expect(distance(box(200, 0), box(0, 0), 'right')).toBe(Infinity);
    expect(distance(box(0, 100), box(0, 0), 'down')).toBe(Infinity);
  });
  it('prefers the same row to something closer on another', () => {
    const from = box(0, 0);
    expect(distance(from, box(400, 0), 'right')).toBeLessThan(distance(from, box(110, 80), 'right'));
  });
  it('goes straight down before it goes sideways', () => {
    const from = box(300, 0);
    expect(distance(from, box(300, 200), 'down')).toBeLessThan(distance(from, box(0, 120), 'down'));
  });
  it('reaches a wide row from anywhere above it', () => {
    expect(distance(box(900, 0), box(0, 100, 1200, 60), 'down')).toBeLessThan(Infinity);
  });
});

describe('keys', () => {
  it('knows remotes by name and by code', () => {
    expect(press('GoBack')).toBe('Back');
    expect(press('Unidentified', { keyCode: 461 })).toBe('Back');
    expect(press('Unidentified', { keyCode: 10009 })).toBe('Back');
    expect(press('MediaPlayPause')).toBe('MediaPlayPause');
  });
  it('writes modifiers one way', () => {
    expect(press('K', { ctrlKey: true, shiftKey: true })).toBe('Mod+k');
    expect(press('?', { shiftKey: true })).toBe('?');
    expect(press('F10', { shiftKey: true })).toBe('Shift+F10');
    expect(press(' ')).toBe('Space');
    expect(press('M', { shiftKey: true })).toBe('m');
  });
  it('gives every key one meaning in a scope', () => {
    for (const scope of ['global', 'guide', 'player'] as const) {
      const all = KEYMAP.filter((b) => b.scope === scope).flatMap((b) => [...b.keys] as string[]);
      expect(all.filter((k, i) => all.indexOf(k) !== i)).toEqual([]);
    }
  });
});

describe('something in focus that is taken away', () => {
  it('hands the focus to the nearest thing in the same row', () => {
    document.body.innerHTML = '<main></main>';
    const main = document.querySelector('main')!;
    const put = (name: string, x: number, y: number) => {
      const b = document.createElement('button');
      b.id = name;
      const r = box(x, y);
      b.getBoundingClientRect = () => r;
      b.getClientRects = () => [r] as unknown as DOMRectList;
      main.append(b);
      return b;
    };
    put('top', 200, 0);
    const gone = put('gone', 200, 100);
    put('next', 310, 100);
    put('below', 200, 200);
    const stop = watchFocus();
    gone.focus();
    expect(recover()).toBe(false); // nothing is lost yet
    gone.remove();
    expect(recover()).toBe(true);
    expect(document.activeElement?.id).toBe('next');
    stop();
  });
  it('leaves another page to begin where that page says', () => {
    document.body.innerHTML = '<main><button id="poster"></button></main>';
    const stop = watchFocus();
    document.getElementById('poster')!.focus();
    // The page of what was pressed takes its place: its poster is gone, and nothing was taken away.
    history.pushState(null, '', '/title/m:dune');
    document.querySelector('main')!.innerHTML = '<button id="play"></button><button id="seen"></button>';
    expect(recover()).toBe(false);
    expect(document.activeElement).toBe(document.body);
    history.pushState(null, '', '/');
    stop();
  });
});

describe('with a remote, what was pressed and is gone', () => {
  const button = (into: Element, name: string, y: number) => {
    const b = document.createElement('button');
    b.id = name;
    const r = box(100, y);
    b.getBoundingClientRect = () => r;
    b.getClientRects = () => [r] as unknown as DOMRectList;
    into.append(b);
    return b;
  };
  const frame = () => new Promise((done) => setTimeout(done, 40));

  it('hands the focus on by itself, on the page and in a sheet', async () => {
    document.body.innerHTML = '<main></main>';
    document.documentElement.setAttribute('data-remote', '');
    const stop = watchFocus();
    const main = document.querySelector('main')!;
    const first = button(main, 'first', 0);
    button(main, 'second', 100);
    first.focus();
    first.remove(); // nobody is asked to do anything about it
    await frame();
    expect(document.activeElement?.id).toBe('second');

    const sheet = document.createElement('div');
    sheet.setAttribute('data-layer', '');
    document.body.append(sheet);
    const picked = button(sheet, 'picked', 0);
    button(sheet, 'change', 100);
    picked.focus();
    picked.remove();
    await frame();
    expect(document.activeElement?.id, 'within the sheet, not on the page under it').toBe('change');
    stop();
    document.documentElement.removeAttribute('data-remote');
  });
});
