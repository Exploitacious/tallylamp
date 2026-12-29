import { describe, expect, it } from 'vitest';
import type { EpisodeLine, Season, TitlePage } from '../../lib/api';
import { folded, primary, trailerUrl, upTo } from './episodes';

const episode = (season: number, number: number, seen = false): EpisodeLine => ({
  key: `s:x/${season}/${number}`,
  season,
  number,
  copies: [
    { source: `episode:${season}${number}1`, rawName: '', lang: 'fr', rank: 0 },
    { source: `episode:${season}${number}2`, rawName: '', lang: 'en', rank: 1 },
    { source: `episode:${season}${number}3`, rawName: '', lang: 'en', tags: ['Multi-sub'], rank: 2 },
  ],
  added: '',
  seen,
});
const season = (number: number, n: number, watched = 0): Season => ({
  number,
  name: number ? `Season ${number}` : 'Specials',
  episodes: Array.from({ length: n }, (_, i) => episode(number, i + 1, i < watched)),
});
const seen = (e: { seen: boolean }) => e.seen;
const show = (seasons: Season[], resume?: TitlePage['resume']): TitlePage => ({
  card: { key: 's:x', kind: 'show', title: 'X' },
  title: { key: 's:x', kind: 'show', name: 'X', added: '', copies: [] },
  copies: [],
  seasons,
  ...(resume ? { resume } : {}),
});
const film = (more: object): TitlePage => ({
  ...show([]),
  card: { key: 'm:x', kind: 'film', title: 'X', ...more },
});

describe('the big button', () => {
  it('says where a film goes on, and offers a plain start otherwise', () => {
    expect(primary(film({}), seen)).toMatchObject({ label: 'Play', resumes: false });
    expect(primary(film({ progress: { pos: 4462, dur: 9000, updated: 0 } }), seen)).toMatchObject({
      label: 'Resume, 1:14:22',
      resumes: true,
    });
    expect(primary(film({ seen: true }), seen)?.label).toBe('Watch again');
  });
  it('names the episode, and does not send anyone to the specials first', () => {
    const next = { key: 's:x/2/4', kind: 'episode', title: 'X' };
    expect(primary(show([season(0, 2), season(1, 3)]), seen)?.label).toBe('Play S1 E1');
    expect(primary(show([season(2, 6, 3)], next), seen)?.label).toBe('Play S2 E4');
    expect(
      primary(show([season(2, 6, 3)], { ...next, progress: { pos: 1560, dur: 2640, updated: 0 } }), seen)?.label,
    ).toBe('Resume S2 E4, 18 minutes left');
    expect(primary(show([season(0, 2), season(1, 3, 3)]), seen)).toMatchObject({
      label: 'Watch again from S1 E1',
      target: { key: 's:x/1/1', at: 0 },
    });
  });
  it('has nothing to say before the episodes are here', () => {
    expect(primary({ ...show([]), pending: true }, seen)).toBeUndefined();
  });
});

describe('the list of episodes', () => {
  it('folds what was watched, unless one before the next was skipped', () => {
    const line = season(1, 10, 6).episodes;
    expect(folded(line, 's:x/1/7', seen)).toBe(6);
    expect(folded(line, 's:x/1/3', seen)).toBe(0);
    expect(folded([episode(1, 1, true), episode(1, 2), ...line.slice(2)], 's:x/1/7', seen)).toBe(0);
    expect(folded(line, undefined, seen)).toBe(0);
  });
  it('marks up to here across seasons, in the order of the story and without the specials', () => {
    const all = [season(0, 2), season(2, 4), season(1, 2, 1)];
    expect(upTo(all, 's:x/2/2', seen)).toEqual(['s:x/1/2', 's:x/2/1', 's:x/2/2']);
    expect(upTo(all, 's:x/0/2', seen)).toEqual(['s:x/0/1', 's:x/0/2']);
  });
});

it('links to a trailer only when it is a web address', () => {
  expect(trailerUrl('dQw4w9WgXcQ')).toBe('https://www.youtube.com/watch?v=dQw4w9WgXcQ');
  expect(trailerUrl('https://example.com/t')).toBe('https://example.com/t');
  expect(trailerUrl('javascript:alert(1)')).toBeUndefined();
  expect(trailerUrl('soon')).toBeUndefined();
});
