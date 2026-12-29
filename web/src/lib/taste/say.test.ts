import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { marks, notices, type Card, type Taste } from '../api';
import { ApiError } from '../api/client';
import { forget } from '../api/turns';
import { setTaste, startOver } from './say';

/** What was sent, and what the server answers. */
const h = vi.hoisted(() => ({ put: vi.fn(), del: vi.fn() }));
vi.mock('../api/client', async (real) => {
  const mod = await real<typeof import('../api/client')>();
  return { ...mod, put: h.put, del: h.del };
});
const sent = () => [
  ...h.put.mock.calls.map((c) => `PUT ${c[0] as string} ${(c[1] as { verdict: string }).verdict}`),
  ...h.del.mock.calls.map((c) => `DELETE ${c[0] as string}`),
];
const card = (key: string, more: Partial<Card> = {}): Card => ({ key, kind: 'film', title: key, ...more });
const undo = () => notices.items.at(-1)!.action!.run();
const flush = () => vi.advanceTimersByTimeAsync(0);
const taste = (more: Card[] = [], less: Card[] = []): Taste => ({
  more,
  less,
  genres: [],
  from: 0,
  offer: [],
  allGenres: [],
});

beforeEach(() => {
  vi.useFakeTimers();
  h.put.mockResolvedValue({ undo: 'put' });
  h.del.mockResolvedValue({ undo: 'press' }); // a removal answers with what takes it back
  marks.clear();
  notices.items = [];
});
afterEach(async () => {
  await vi.advanceTimersByTimeAsync(10_000);
  vi.useRealTimers();
  vi.resetAllMocks();
});

describe('not for me', () => {
  it('is gone at once, and told to the server only when Undo has passed', async () => {
    setTaste(card('m:a'), 'less');
    expect(marks.taste(card('m:a'))).toBe('less');
    await vi.advanceTimersByTimeAsync(6000);
    expect(sent()).toEqual([]);
    await vi.advanceTimersByTimeAsync(400);
    expect(sent()).toEqual(['PUT taste/m%3Aa?undo=1 less']);
    expect(marks.taste(card('m:a'))).toBe('less');
  });
  it('is never sent once it was taken back, and what was said before stands again', async () => {
    setTaste(card('m:a', { taste: 'more' }), 'less');
    undo();
    expect(marks.taste(card('m:a', { taste: 'more' }))).toBe('more');
    await vi.advanceTimersByTimeAsync(10_000);
    expect(sent()).toEqual([]);
  });
  it('said of an episode is said of its show', async () => {
    setTaste(card('s:b/2/3', { kind: 'episode' }), 'less');
    expect(marks.taste(card('s:b', { kind: 'show' }))).toBe('less');
    expect(marks.taste(card('s:b/1/1', { kind: 'episode' }))).toBe('less');
    await vi.advanceTimersByTimeAsync(7000);
    expect(sent()).toEqual(['PUT taste/s%3Ab?undo=1 less']);
  });
  it('gives way to "more like this" said while it still waited', async () => {
    setTaste(card('m:a'), 'less');
    setTaste(card('m:a'), 'more');
    await vi.advanceTimersByTimeAsync(10_000);
    expect(sent()).toEqual(['PUT taste/m%3Aa?undo=1 more']);
    expect(marks.taste(card('m:a'))).toBe('more');
  });
});

describe('more like this', () => {
  it('is sent at once, and taken back the same way', async () => {
    setTaste(card('m:a'), 'more');
    await flush();
    setTaste(card('m:a', { taste: 'more' }), '');
    await flush();
    expect(sent()).toEqual(['PUT taste/m%3Aa?undo=1 more', 'DELETE taste/m%3Aa?undo=1']);
    expect(marks.taste(card('m:a', { taste: 'more' }))).toBe('');
  });
  it('takes itself back when the server refuses', async () => {
    h.put.mockRejectedValue(new ApiError(500, 'broke', 'That did not stick.'));
    setTaste(card('m:a'), 'more', true);
    expect(marks.taste(card('m:a'))).toBe('more');
    await flush();
    expect(marks.taste(card('m:a'))).toBe('');
    expect(notices.items.at(-1)?.say).toBe('That did not stick.');
  });
  it('says nothing from the picker, where the tick is the answer', () => {
    setTaste(card('m:a'), 'more', true);
    expect(notices.items).toEqual([]);
  });
});

describe('another screen', () => {
  it('is believed about a title once it has spoken of it', async () => {
    setTaste(card('m:a'), 'less');
    await vi.advanceTimersByTimeAsync(7000);
    forget('taste', 'm:a');
    expect(marks.taste(card('m:a', { taste: 'more' }))).toBe('more');
  });
  it('does not take back what still waits for Undo here', () => {
    setTaste(card('m:a'), 'less');
    forget('taste', 'm:a');
    expect(marks.taste(card('m:a'))).toBe('less');
  });
  it('starting over there clears what was said here', async () => {
    setTaste(card('m:a'), 'more', true);
    await flush();
    forget('taste');
    expect(marks.taste(card('m:a'))).toBe('');
  });
});

describe('starting over', () => {
  it('leaves nothing said about anything', async () => {
    const liked = card('m:a', { taste: 'more' });
    expect(await startOver(taste([liked]))).toBe(true);
    expect(sent()).toEqual(['DELETE taste']);
    expect(marks.taste(liked)).toBe('');
  });
});
