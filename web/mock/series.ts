import type { Card, Recording, Series, SeriesFind, SeriesRule, SeriesShowing, SeriesTry } from '../src/lib/api/types';
import { allChannels, channelCard, findChannel, schedule, type Chan } from './catalog.ts';
import { now } from './clock.ts';

/**
 * Series in the pretend house. The real rules are the server's (internal/keep); these are just clever enough for the screens to have
 * something to say: nights, about when, one a night, and repeats by name.
 */
const DAYS = ['Sundays', 'Mondays', 'Tuesdays', 'Wednesdays', 'Thursdays', 'Fridays', 'Saturdays'];
const bare = (t: string) =>
  t
    .toLowerCase()
    .replace(/^(?:the|a) /, '')
    .replace(/ with .*$/, '')
    .replace(/[^a-z0-9]+/g, ' ')
    .trim();
const clock = (at: string) => {
  const [h = 0, m = 0] = at.split(':').map(Number);
  return `${h % 12 || 12}${m ? `:${String(m).padStart(2, '0')}` : ''} ${h < 12 ? 'AM' : 'PM'}`;
};

export function say(r: SeriesRule, channel: string): string {
  const nights = (r.nights ?? []).map((n) => DAYS[n]!).join(' and ');
  const who = r.names?.length ? r.names.join(' or ') : '';
  const when = who
    ? nights
      ? `${nights}${r.either ? ` or any night with ${who},` : ` with ${who}`}`
      : `any night with ${who}`
    : nights;
  const about = r.at ? `${when || 'every night'} about ${clock(r.at)}` : when || 'whenever it is';
  const n = r.keepN ?? 0;
  const stay =
    r.keep === 'last'
      ? `keeps the last ${n}`
      : r.keep === 'watched'
        ? n
          ? `gone ${n} days after it is watched`
          : 'gone once it is watched'
        : 'keeps them all';
  return `${r.title}, ${about} on ${channel}, ${r.every ? 'repeats too' : 'new episodes'}, ${stay}.`;
}

/** What a rule makes of the pretend guide. */
export function choose(r: SeriesRule, c: Chan): { coming: SeriesShowing[]; leftOut: SeriesShowing[] } {
  const coming: SeriesShowing[] = [];
  const leftOut: SeriesShowing[] = [];
  const nights = new Set<string>();
  for (const p of schedule(c, now(), now() + 3 * 86_400)) {
    if (bare(p.t) !== bare(r.title) || p.s <= now()) continue;
    const evening = new Date((p.s - 5 * 3600) * 1000);
    if (r.nights?.length && !r.nights.includes(evening.getDay())) continue;
    if (r.at) {
      const [h = 0, m = 0] = r.at.split(':').map(Number);
      const off = new Date(p.s * 1000).getHours() * 60 + new Date(p.s * 1000).getMinutes() - h * 60 - m;
      if (off < -60 || off > 90) continue;
    }
    const s = { start: p.s, stop: p.e, title: p.t, ...(p.sub ? { sub: p.sub } : {}) };
    const day = evening.toDateString();
    if ((p.f ?? 0) & 4 && !r.every) leftOut.push({ ...s, why: 'A repeat from December 7' });
    else if (nights.has(day) && !r.every) leftOut.push({ ...s, why: 'The same episode again' });
    else {
      nights.add(day);
      coming.push(s);
    }
  }
  return { coming, leftOut: leftOut.slice(0, 6) };
}

const WAIT = 'Nothing on the schedule yet. The guide reaches Saturday.';

export function tryRule(r: SeriesRule, series: readonly Series[]): SeriesTry | undefined {
  const c = findChannel(r.channel);
  if (!c) return undefined;
  const late = !!r.at && Number(r.at.slice(0, 2)) >= 22;
  const rule = { padStart: 1, padStop: late ? 10 : 5, ...r };
  const { coming, leftOut } = choose(r, c);
  const same = series.find((s) => s.channel === r.channel && bare(s.title) === bare(r.title));
  return {
    rule,
    say: say(r, c.model.name),
    coming,
    leftOut,
    ...(coming.length ? {} : { wait: WAIT }),
    ...(c.model.catchup ? { archive: true } : {}),
    ...(same ? { exists: same.id } : {}),
  };
}

export function find(q: string, series: readonly Series[]): SeriesFind {
  const [, title = q.trim(), who] = /^(.*?)\s+with\s+(.+)$/i.exec(q) ?? [];
  const shows: SeriesFind['shows'] = [];
  for (const c of allChannels) {
    const p = schedule(c, now() - 3600, now() + 86_400).find((x) => bare(x.t).includes(bare(title)));
    if (!p) continue;
    const at = new Date(p.s * 1000);
    const known = series.find((s) => s.channel === c.model.key && bare(s.title) === bare(p.t));
    shows.push({
      title: p.t,
      channel: channelCard(c),
      at: `${String(at.getHours()).padStart(2, '0')}:${String(at.getMinutes()).padStart(2, '0')}`,
      next: p.s,
      ...(known ? { series: known.id } : {}),
    });
    if (shows.length === 6) break;
  }
  return { title, ...(who ? { names: [who] } : {}), shows };
}

/** A series with everything its page shows. */
export function view(s: { id: number; rule: SeriesRule }, recordings: readonly Recording[]): Series {
  const c = findChannel(s.rule.channel)!;
  const its = recordings.filter((r) => r.series === s.id);
  const coming = its
    .filter((r) => r.state === 'scheduled' || r.state === 'recording' || r.state === 'waiting')
    .sort((a, b) => a.start - b.start);
  const next = coming.find((r) => r.state === 'scheduled');
  const kept = its.filter((r) => r.bytes);
  return {
    id: s.id,
    title: s.rule.title,
    channel: c.model.key,
    channelName: c.model.name,
    card: { ...channelCard(c), on: undefined } as unknown as Card,
    ...(s.rule.must ? { must: true } : {}),
    kept: kept.length,
    bytes: kept.reduce((n, r) => n + (r.bytes ?? 0), 0),
    ...(next ? { next } : {}),
    rule: { padStart: 1, padStop: 10, ...s.rule },
    say: say(s.rule, c.model.name),
    coming,
    leftOut: choose(s.rule, c).leftOut,
    ...(coming.length ? {} : { wait: WAIT }),
    ...(c.model.catchup ? { archive: true } : {}),
  };
}
