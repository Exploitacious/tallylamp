/** A client for fakepanel's controls (cmd/fakepanel/panel/control.go). */

export interface Conn {
  id: string;
  kind: 'live' | 'movie' | 'series' | 'timeshift';
  source: string;
  account: string;
  client?: string;
  external?: boolean;
  shared?: boolean;
}

export interface State {
  active: Conn[];
  opens: number;
  overlaps: number;
  violations: number;
  refusals: number;
  log: { at: string; event: string; source?: string; account?: string }[];
}

export interface LiveRow {
  stream_id: number;
  name: string;
  tv_archive: number;
}

export interface MovieRow {
  stream_id: number;
  name: string;
  container_extension: string;
  stream_icon: string | null;
}

export interface SeriesRow {
  series_id: number;
  name: string;
}

export type FaultMode = 'refuse' | 'stall' | 'drop' | 'slow' | '404' | 'denied' | 'error' | 'off';

export class Panel {
  readonly url: string;

  constructor(url: string) {
    this.url = url;
  }

  private async call<T>(method: 'GET' | 'POST', path: string, query: Record<string, string> = {}): Promise<T> {
    const u = new URL(path, this.url);
    for (const [k, v] of Object.entries(query)) u.searchParams.set(k, v);
    const res = await fetch(u, { method, signal: AbortSignal.timeout(10_000) });
    const body = await res.text();
    if (!res.ok) throw new Error(`fakepanel ${method} ${u.pathname}: ${res.status} ${body}`);
    return JSON.parse(body) as T;
  }

  private list<T>(action: string): Promise<T[]> {
    return this.call<T[]>('GET', '/player_api.php', { username: 'demo', password: 'demo', action });
  }

  live = () => this.list<LiveRow>('get_live_streams');
  movies = () => this.list<MovieRow>('get_vod_streams');
  series = () => this.list<SeriesRow>('get_series');

  state = () => this.call<State>('GET', '/_panel/state');
  /** What Tallylamp has open at the provider: never more than one thing. */
  ours = async () => (await this.state()).active.filter((c) => c.client?.startsWith('Tallylamp'));
  reset = () => this.call('POST', '/_panel/reset');

  /** An outside app takes the line, on a source or on the first channel. */
  hold(
    source?: string,
    name = 'Living room TV',
    queue = false,
    extra: Record<string, string> = {},
  ): Promise<{ id: string; source: string }> {
    const q: Record<string, string> = { name, queue: queue ? '1' : '0', ...extra };
    if (source) q.source = source;
    return this.call('POST', '/_panel/hold', q);
  }

  release = (id?: string) => this.call('POST', '/_panel/release', id ? { id } : {});
  /** Every connection breaks off, as on a bad evening. */
  cut = () => this.call('POST', '/_panel/release', { all: '1' });

  /** Make a source ("live:1001", "movie:…", "api" or "*") misbehave. */
  fail(source: string, mode: FaultMode, extra: Record<string, string> = {}) {
    return this.call('POST', '/_panel/fail', { source, mode, ...extra });
  }

  rename(source: string, name = ''): Promise<{ name: string }> {
    return this.call('POST', '/_panel/rename', { source, name });
  }

  /** Take an episode out of every copy of a show, as if the provider never got it. */
  lose(series: number, season: number, episode: number) {
    return this.call('POST', '/_panel/lose', {
      series: String(series),
      season: String(season),
      episode: String(episode),
    });
  }

  /** The guide says that this is on then, whatever it said before. Times are unix seconds. */
  program(
    source: string,
    p: { title: string; start: number; stop: number; sub?: string; desc?: string; host?: string },
  ) {
    return this.call('POST', '/_panel/program', {
      source,
      ...Object.fromEntries(Object.entries(p).map(([k, v]) => [k, String(v)])),
    });
  }

  config(
    settings: Partial<
      Record<'firstByteMs' | 'movieFirstByteMs' | 'burstMs' | 'movieRate' | 'cap' | 'releaseMs', number>
    >,
  ) {
    const q = Object.fromEntries(Object.entries(settings).map(([k, v]) => [k, String(v)]));
    return this.call('POST', '/_panel/config', q);
  }

  /** The stream ids of every row whose name matches: the copies of one channel. */
  /** A TV app: it asks for a channel, and goes on asking for as long as it is on. */
  tv(id: number) {
    const stop = new AbortController();
    const it = { got: 0, off: async () => {} };
    const watching = (async () => {
      while (!stop.signal.aborted) {
        const res = await fetch(`${this.url}/live/tv/tv/${id}.ts`, { signal: stop.signal }).catch(() => undefined);
        if (res?.ok) {
          it.got++;
          const reader = res.body!.getReader();
          while (!(await reader.read().catch(() => ({ done: true }))).done);
        }
        await new Promise((r) => setTimeout(r, 1_000));
      }
    })();
    it.off = async () => {
      stop.abort();
      await watching;
    };
    return it;
  }

  async channelIds(name: RegExp): Promise<number[]> {
    const ids = (await this.live()).filter((r) => name.test(r.name)).map((r) => r.stream_id);
    if (ids.length === 0) throw new Error(`fakepanel has no channel matching ${name}`);
    return ids;
  }
}
