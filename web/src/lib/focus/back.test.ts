// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from 'vitest';
import { leftTheField } from './back';

describe('Back while somebody is typing', () => {
  let field: HTMLInputElement;
  beforeEach(() => {
    document.body.innerHTML = '<input />';
    field = document.querySelector('input')!;
    field.focus();
  });

  it('goes on to close the sheet that is open over the page, also from its field', () => {
    expect(leftTheField(document.activeElement, 1, false)).toBe(false);
    expect(document.activeElement).toBe(field); // nothing was done here: the sheet goes, and its field with it
  });

  it('only leaves the field on a page', () => {
    expect(leftTheField(document.activeElement, 0, false)).toBe(true);
    expect(document.activeElement).not.toBe(field);
  });

  it('leaves the field and goes back with one press on a TV', () => {
    expect(leftTheField(document.activeElement, 0, true)).toBe(false);
    expect(document.activeElement).not.toBe(field);
  });

  it('is no business of anything that is not a field', () => {
    expect(leftTheField(document.body, 0, false)).toBe(false);
  });
});
