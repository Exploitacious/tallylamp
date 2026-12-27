import { describe, expect, it } from 'vitest';
import { trackName } from './engine';

describe('the name of a track', () => {
  it('says its language once', () => {
    expect(trackName({ name: 'en', lang: 'en' }, 0)).toBe('English');
    expect(trackName({ name: 'eng', lang: 'en' }, 0)).toBe('English');
    expect(trackName({ name: 'English', lang: 'en' }, 0)).toBe('English');
  });
  it('keeps what the name adds', () => {
    expect(trackName({ name: 'SDH', lang: 'en' }, 0)).toBe('English, SDH');
    expect(trackName({ name: 'Commentary', lang: 'fr', forced: true }, 0)).toBe('French, Commentary, forced');
    expect(trackName({}, 1)).toBe('Track 2');
  });
});
