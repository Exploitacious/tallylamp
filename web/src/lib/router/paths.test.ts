import { describe, expect, it } from 'vitest';
import { compile, queryString } from './paths';

describe('paths', () => {
  it('takes keys with slashes and colons there and back', () => {
    const r = compile('/watch/:key*');
    const path = r.build({ key: 's:severance-2022/2/4' });
    expect(path).toBe('watch/s:severance-2022/2/4');
    expect(r.match(path)).toEqual({ key: 's:severance-2022/2/4' });
  });
  it('keeps odd characters out of the path structure', () => {
    const r = compile('/guide/:scope?');
    const path = r.build({ scope: 'group:US | USA / NEWS?' });
    expect(path).not.toMatch(/[ ?]|\/NEWS/);
    expect(r.match(path)).toEqual({ scope: 'group:US | USA / NEWS?' });
  });
  it('tells an optional part from a missing one', () => {
    expect(compile('/guide/:scope?').match('guide')).toEqual({});
    expect(compile('/title/:key').match('title')).toBeNull();
    expect(compile('/movies').match('movies/all')).toBeNull();
    expect(compile('/').match('')).toEqual({});
  });
  it('does not throw on an address typed by hand', () => {
    expect(compile('/title/:key').match('title/100%')).toEqual({ key: '100%' });
  });
  it('leaves empty filters out of the address', () => {
    expect(queryString({ genre: 'crime', q: '', uhd: true, unseen: false, rating: undefined })).toBe(
      '?genre=crime&uhd=1',
    );
  });
});
