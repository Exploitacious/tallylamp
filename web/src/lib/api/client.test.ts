import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, ApiError, ConflictError, imageFor } from './client';
import { later } from './later';

const answer = (status: number, body: unknown) =>
  new Response(typeof body === 'string' ? body : JSON.stringify(body), { status });
const serve = (fn: (url: string, init: RequestInit) => Response | Promise<Response>) => {
  const spy = vi.fn((url: string, init: RequestInit) => Promise.resolve(fn(url, init)));
  vi.stubGlobal('fetch', spy);
  return spy;
};
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe('the client', () => {
  it('uses the sentence the server wrote', async () => {
    serve(() => answer(403, { error: { code: 'wrong_pin', message: "That isn't the PIN." } }));
    await expect(later.chooseProfile({ id: 'p1' })).rejects.toMatchObject({
      status: 403,
      code: 'wrong_pin',
      message: "That isn't the PIN.",
    });
  });
  it('turns a 409 from play into a question', async () => {
    serve(() => answer(409, { title: 'Mila is watching', body: '', holder: {}, options: [] }));
    await expect(api.play({ target: { key: 'c:us:x' }, caps: {} as never, quality: 'auto' })).rejects.toBeInstanceOf(
      ConflictError,
    );
  });
  it('ends by its own name what was opened for a play that nobody waits for any more', async () => {
    const sent: string[] = [];
    let ask = '';
    serve((url: string, init: RequestInit) => {
      sent.push(`${init.method} ${url.split('/api/')[1]}`);
      if (init.method === 'DELETE') return new Response(null, { status: 204 });
      ask = (JSON.parse(init.body as string) as { ask: string }).ask;
      return new Promise((_, no) =>
        init.signal!.addEventListener('abort', () => no(new DOMException('aborted', 'AbortError'))),
      );
    });
    const stop = new AbortController();
    const playing = api.play(
      { target: { key: 'c:us:x' }, caps: {} as never, quality: 'auto' },
      { signal: stop.signal },
    );
    await vi.waitFor(() => expect(ask).toMatch(/^\w{6,}$/));
    stop.abort();
    await expect(playing).rejects.toMatchObject({ name: 'AbortError' });
    expect(sent).toEqual(['POST play', `DELETE play/${ask}`]);
  });
  it('does not mistake the page of something in between for an answer', async () => {
    serve(() => answer(200, '<html>Sign in to the hotel</html>'));
    await expect(api.boot()).rejects.toMatchObject({ code: 'not_json' });
  });
  it('asks a second time when a connection blinks, but not for what must happen once', async () => {
    let n = 0;
    const get = serve(() => {
      if (n++ === 0) throw new TypeError('network changed');
      return answer(200, { rows: [] });
    });
    await expect(api.home()).resolves.toEqual({ rows: [] });
    expect(get).toHaveBeenCalledTimes(2);
    const post = serve(() => {
      throw new TypeError('down');
    });
    await expect(later.addList('Mine', [])).rejects.toMatchObject({ status: 0, code: 'unreachable' });
    expect(post).toHaveBeenCalledTimes(1);
    // Saying twice which feed comes first, or what this one screen plays, is saying it once.
    await expect(later.setFirst('c:us:x', 'live:1')).rejects.toMatchObject({ code: 'unreachable' });
    expect(post).toHaveBeenCalledTimes(3);
    await expect(api.play({ target: { key: 'c:us:x' }, caps: {} as never, quality: 'auto' })).rejects.toMatchObject({
      code: 'unreachable',
    });
    expect(post).toHaveBeenCalledTimes(6); // and once the end of what it may have opened
    // A favorite is sent once: sent again, the server would answer that this press added nothing.
    await expect(api.setFavorite('c:us:x')).rejects.toMatchObject({ code: 'unreachable' });
    expect(post).toHaveBeenCalledTimes(7);
  });
  it('gives up at the deadline and says so', async () => {
    vi.useFakeTimers();
    vi.stubGlobal(
      'fetch',
      (_: string, init: RequestInit) =>
        new Promise((_ok, no) =>
          init.signal!.addEventListener('abort', () => no(new DOMException('aborted', 'AbortError'))),
        ),
    );
    const asked = api.home({ deadline: 1000 });
    const seen = expect(asked).rejects.toMatchObject({ code: 'deadline' });
    await vi.advanceTimersByTimeAsync(1500);
    await seen;
  });
  it('passes on an abort as an abort', async () => {
    vi.stubGlobal(
      'fetch',
      (_: string, init: RequestInit) =>
        new Promise((_ok, no) =>
          init.signal!.addEventListener('abort', () => no(new DOMException('aborted', 'AbortError'))),
        ),
    );
    const stop = new AbortController();
    const asked = api.search('x', false, { signal: stop.signal });
    stop.abort();
    await expect(asked).rejects.not.toBeInstanceOf(ApiError);
  });
  it('keeps keys whole and unsafe characters harmless', async () => {
    const spy = serve(() => new Response(null, { status: 204 }));
    await later.setSeen('s:show-2022/2/4', true);
    expect(spy.mock.calls[0]![0]).toMatch(/api\/seen\/s%3Ashow-2022\/2\/4\?undo=1$/);
    await api.forgetReminder('group:US | USA?');
    expect(spy.mock.calls[1]![0]).toMatch(/reminders\/group%3AUS%20%7C%20USA%3F$/);
    expect(spy.mock.calls[1]![1].method).toBe('DELETE');
  });
  it('asks for a picture no smaller than it is shown', () => {
    vi.stubGlobal('devicePixelRatio', 2);
    expect(imageFor('p1', 168)).toMatch(/\/img\/p1\/360$/);
    vi.stubGlobal('devicePixelRatio', 1);
    expect(imageFor('p1', 1400)).toMatch(/\/1280$/);
  });
});
