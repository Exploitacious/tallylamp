import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Boot, Line } from './api/types';
import { byItself, lastToOpen, openLast } from './resume';

const boot = (line: Partial<Line>, on = true): Boot =>
  ({
    state: 'ready',
    prefs: { resumeLive: on },
    recent: [
      { key: 'c:us:cnn', kind: 'channel', title: 'CNN' },
      { key: 'c:us:espn', kind: 'channel', title: 'ESPN' },
    ],
    line: { state: 'free', say: '', ...line },
  }) as Boot;

describe('open on the last channel', () => {
  let left: string | null = null;
  beforeEach(() => {
    left = null;
    vi.stubGlobal('sessionStorage', { getItem: () => left });
  });

  it('opens it when the line is free, or when it is what is on', () => {
    expect(lastToOpen(boot({}))).toBe('c:us:cnn');
    expect(lastToOpen(boot({ state: 'busy', join: { key: 'c:us:cnn' } }))).toBe('c:us:cnn');
  });

  it('takes nothing from anybody', () => {
    expect(lastToOpen(boot({ state: 'busy', join: { key: 'c:us:espn' } }))).toBeUndefined();
    expect(lastToOpen(boot({ state: 'busy' }))).toBeUndefined();
    expect(lastToOpen(boot({ state: 'unknown' }))).toBeUndefined();
  });

  it('does nothing unless it was asked for and there is a last one', () => {
    expect(lastToOpen(boot({}, false))).toBeUndefined();
    expect(lastToOpen({ ...boot({}), recent: [] })).toBeUndefined();
    expect(lastToOpen({ ...boot({}), state: 'pick-profile' })).toBeUndefined();
    expect(lastToOpen(undefined)).toBeUndefined();
  });

  it('counts as nobody pressing, once, and leaves a reloaded page alone', () => {
    const open = vi.fn();
    openLast(boot({}), open);
    expect(open).toHaveBeenCalledWith('c:us:cnn');
    expect(byItself('c:us:cnn')).toBe(true);
    expect(byItself('c:us:cnn')).toBe(false);

    open.mockClear();
    left = '{"target":{"key":"m:dune-2021"}}';
    openLast(boot({}), open);
    expect(open).not.toHaveBeenCalled();
  });
});
