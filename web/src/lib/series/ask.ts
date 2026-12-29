import { inTurn } from '../api/turns';
import { ApiError, get, post, put, type CallOptions } from '../api/client';
import { asked, by, held, laterData } from '../api/later';
import type { Recording, Series, SeriesFind, SeriesRule, SeriesTry } from '../api/types';

/**
 * The series as it is now, its rule readable: of a locked channel that takes the PIN. Without it the rule reads "Locked",
 * which a form would show and then save over the rule.
 */
async function now(id: number): Promise<Series> {
  const read = async () => (await get<Series[]>('series')).find((s) => s.id === id);
  let s = await read();
  if (s?.card.lock === 'shut' && (await asked({ code: 'locked', message: '', key: s.channel }, 'PUT', undefined)))
    s = await read();
  if (!s) throw new ApiError(404, 'gone', "This series isn't set to record.");
  if (s.card.lock === 'shut') throw new ApiError(403, 'locked', 'This channel is locked.');
  return s;
}

/** `rule` as far as it differs from `was`, laid over `has`: what somebody else changed meanwhile stays. */
function overlaid(has: SeriesRule, rule: SeriesRule, was: SeriesRule): SeriesRule {
  const out: Record<string, unknown> = { ...has };
  const [mine, before] = [rule, was] as unknown as Record<string, unknown>[];
  for (const k of new Set([...Object.keys(mine!), ...Object.keys(before!)]))
    if (JSON.stringify(mine![k]) !== JSON.stringify(before![k])) out[k] = mine![k];
  return out as unknown as SeriesRule;
}

/** As `held`: the rule and the showings it has set, at once as the server now has them. */
function ruled(now: Series): Series {
  laterData.series().patch((all) => all.map((s) => (s.id === now.id ? now : s)));
  now.coming.forEach(held);
  return now;
}

/** The requests about series that only their own pages make, so that they load with those. */
export const ask = {
  find: (q: string, o?: CallOptions) => get<SeriesFind>('series/find', { q }, o),
  try: (r: SeriesRule, o?: CallOptions) => post<SeriesTry>('series/try', r, o),
  add: (r: SeriesRule) => post<Series>('series', r).then(ruled),
  now,
  /** Saves what was changed in the form. `was`: the rule as the form began. */
  change: (id: number, rule: SeriesRule, was: SeriesRule) =>
    inTurn(`series/${id}`, async (n) =>
      ruled(await put<Series>(by(`series/${id}`, n), overlaid((await now(id)).rule, rule, was))),
    ),
  /** Records a showing that a series leaves out. */
  anyway: (id: number, start: number) => post<Recording>(`series/${id}/record`, { start }),
  keep: (rid: number, keep: boolean) =>
    inTurn(`recording/${rid}`, (n) => put<Recording>(by(`recordings/${rid}/keep`, n), { keep }).then(held)),
};
