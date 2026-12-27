import { describe, expect, it } from 'vitest';
import { ENTRIES, find, SECTIONS, unsettled, type Facts } from './index';

/** Everything holds: a grown-up with keys, in a house with everything in it. */
const full = Object.fromEntries(ENTRIES.flatMap((e) => e.needs ?? []).map((n) => [n, true])) as Facts;
full.adult = true;
const found = (q: string, facts: Facts = full) => find(q, facts).map((e) => e.id);
const childs = new Set(SECTIONS.filter((s) => !s.adult).map((s) => s.id));
const words = (id: string, facts: Facts) => {
  const about = SECTIONS.find((s) => s.id === id)!.about;
  return typeof about === 'string' ? about : about(facts);
};

describe('the field that finds a setting', () => {
  it('finds every setting by the name it shows, whatever is in the name', () => {
    expect(ENTRIES.filter((e) => !found(e.name).includes(e.id)).map((e) => e.name)).toEqual([]);
  });

  it('offers a child every setting a child has a control for, and no other', () => {
    const child = { ...full, adult: false };
    for (const e of ENTRIES)
      expect(found(e.name, child).includes(e.id), e.id).toBe(childs.has(e.section) && !e.needs?.includes('adult'));
  });

  it('offers no setting whose row is not there, or not known to be', () => {
    for (const e of ENTRIES)
      for (const need of e.needs ?? [])
        for (const is of [false, undefined])
          expect(found(e.name, { ...full, [need]: is }), `${e.id} without ${need}`).not.toContain(e.id);
  });

  it('asks only what the settings it has found depend on', () => {
    const asked: string[] = [];
    const facts = new Proxy(full, { get: (f, k: keyof Facts) => (asked.push(k), f[k]) });
    find('theme', facts);
    expect(asked.filter((n) => n !== 'adult')).toEqual([]);
  });

  it('does not say that nothing matches while a row that would is not yet known', () => {
    expect(unsettled('hidden groups', { adult: true })).toBe(true);
    expect(unsettled('hidden groups', { adult: true, hiddenGroups: false })).toBe(false);
    expect(unsettled('no such thing', { adult: true })).toBe(false);
  });

  it('knows every setting once', () => {
    expect(new Set(ENTRIES.map((e) => e.id)).size).toBe(ENTRIES.length);
  });
});

describe('what a section says it holds, on a phone', () => {
  it('promises a child no backups, PINs or privacy', () => {
    const child = { ...full, adult: false };
    for (const s of SECTIONS.filter((x) => !x.adult))
      expect(words(s.id, child), s.id).not.toMatch(/backup|PIN|privacy/i);
  });
  it('promises a screen that is only touched no keyboard shortcuts', () => {
    expect(words('about', { ...full, keyboard: false })).not.toMatch(/shortcut/i);
    expect(words('about', full)).toMatch(/shortcuts/);
  });
  it('names the genres to hide and the titles to choose only where they can be', () => {
    expect(words('likes', full)).toBe('Titles you like, your feedback and hidden genres');
    expect(words('likes', { ...full, genres: false })).toBe('Titles you like and your feedback');
    expect(words('likes', { ...full, genres: false, picks: false })).toBe('Genres you watch and your feedback');
  });
});
