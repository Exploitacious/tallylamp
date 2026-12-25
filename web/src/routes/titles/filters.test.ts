import { describe, expect, it } from 'vitest';
import { heldWords, wallWords } from './filters';

describe('what a wall leaves out', () => {
  it('says why in the words of the way of following and their languages', () => {
    expect(heldWords(214, 'read', ['en'])).toBe('214 left out: no English sound or subtitles');
    expect(heldWords(1214, 'read', ['en', 'es'])).toBe('1,214 left out: no English or Spanish sound or subtitles');
    expect(heldWords(3, 'spoken', ['en'])).toBe('3 left out: not spoken in English');
  });
  it('does not list more languages than can be read', () => {
    expect(heldWords(2, 'read', ['en', 'es', 'fr', 'de'])).toBe('2 left out: no sound or subtitles in your languages');
    expect(heldWords(2, 'spoken', [])).toBe('2 left out: not spoken in your languages');
  });
});

describe('the sentence above a wall', () => {
  it('names a language only when the wall keeps to it', () => {
    expect(wallWords('films', 2, { sort: 'new' }, {}, ['en'])).toBe('2 movies in English');
    // With subtitles counting, a wall by itself holds more than what is spoken in their languages.
    expect(wallWords('films', 2, { sort: 'new' }, {}, [])).toBe('2 movies');
    expect(wallWords('films', 2, { sort: 'new', lang: 'any' }, {}, [])).toBe('2 movies in any language');
    expect(wallWords('shows', 1, { sort: 'new', lang: 'ko' }, {}, [])).toBe('1 show in Korean');
  });
});
