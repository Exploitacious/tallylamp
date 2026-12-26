import { afterEach, describe, expect, it, vi } from 'vitest';
import { BASE } from '../api/client';
import { beacon } from './beacon';

/* AGENTS.md, T2: the last word of a page that is going away is how a place is not lost. The player's tests stand in for it. */
afterEach(() => vi.unstubAllGlobals());

describe('the last word of a page', () => {
  it('goes to the beat of the session, and with `end` to the session itself', () => {
    const sent: string[] = [];
    vi.stubGlobal('navigator', { sendBeacon: (url: string) => sent.push(url) });
    beacon('s 1', { state: 'playing', pos: 1, played: 1 } as never, false);
    beacon('s 1', { state: 'paused', pos: 2, played: 0 } as never, true);
    expect(sent).toEqual([`${BASE}api/play/s%201/beat`, `${BASE}api/play/s%201?end=1`]);
  });
});
