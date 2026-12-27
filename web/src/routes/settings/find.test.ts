import { describe, expect, it } from 'vitest';
import { ENTRIES, find, SECTIONS } from './index';

const found = (q: string, adult = true, keyboard = true) => find(q, adult, keyboard).map((e) => e.id);
const childs = new Set(SECTIONS.filter((s) => !s.adult).map((s) => s.id));

describe('the field that finds a setting', () => {
  it('finds every setting by the name it shows, whatever is in the name', () => {
    expect(ENTRIES.filter((e) => !found(e.name).includes(e.id)).map((e) => e.name)).toEqual([]);
  });

  it('offers a child every setting a child has a control for, and no other', () => {
    for (const e of ENTRIES) expect(found(e.name, false).includes(e.id), e.id).toBe(childs.has(e.section) && !e.adult);
  });

  it('offers the list of keys only where keys are listed', () => {
    for (const e of ENTRIES.filter((x) => x.keyboard)) expect(found(e.name, true, false)).not.toContain(e.id);
  });

  it('knows every setting once', () => {
    expect(new Set(ENTRIES.map((e) => e.id)).size).toBe(ENTRIES.length);
  });
});
