import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, del, get, post, put } from './client';
import { saving } from './saving.svelte';

/** What Settings says while a change is on its way, once it is there, and when it is refused. */

let answer: ((status: number) => void)[];
beforeEach(() => {
  vi.useFakeTimers();
  answer = [];
  vi.stubGlobal(
    'fetch',
    () =>
      new Promise<Response>((resolve) =>
        answer.push((status) =>
          resolve(new Response(status === 200 ? '{}' : '{"error":{"code":"no","message":"Not that."}}', { status })),
        ),
      ),
  );
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('what is said about a change', () => {
  it('is on its way, then saved, then nothing', async () => {
    const sent = put('prefs', { clock24: true });
    expect(saving.words).toBe('Saving…');
    answer[0]!(200);
    await sent;
    expect(saving.words).toBe('Saved');
    await vi.advanceTimersByTimeAsync(3000);
    expect(saving.words).toBe('');
  });
  it('is never called saved when one of them is refused', async () => {
    const refused = put('house', { reelGb: 1 }).catch((e: unknown) => e);
    const taken = del('logs/1');
    answer[0]!(409);
    expect(await refused).toBeInstanceOf(ApiError);
    expect(saving.words).toBe('Saving…');
    answer[1]!(200);
    await taken;
    expect(saving.words).toBe('');
  });
  it('says nothing for what only reads, or belongs to a picture that is on', async () => {
    const read = get('home');
    const playing = put('play/abc/place', {});
    const made = post('tokens', { name: 'x' });
    expect(saving.words).toBe('');
    for (const a of answer) a(200);
    await Promise.all([read, playing, made]);
    expect(saving.words).toBe('');
  });
});
