import { inTurn } from '../api/turns';
import { get, post, put, type CallOptions } from '../api/client';
import type { Recording, Series, SeriesFind, SeriesRule, SeriesTry } from '../api/types';

/** The requests about series that only their own pages make, so that they load with those. */
export const ask = {
  find: (q: string, o?: CallOptions) => get<SeriesFind>('series/find', { q }, o),
  try: (r: SeriesRule, o?: CallOptions) => post<SeriesTry>('series/try', r, o),
  add: (r: SeriesRule) => post<Series>('series', r),
  change: (id: number, r: SeriesRule) => inTurn(`series/${id}`, () => put<Series>(`series/${id}`, r)),
  /** Records a showing that a series leaves out. */
  anyway: (id: number, start: number) => post<Recording>(`series/${id}/record`, { start }),
  keep: (rid: number, keep: boolean) =>
    inTurn(`recording/${rid}`, () => put<Recording>(`recordings/${rid}/keep`, { keep })),
};
