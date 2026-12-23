import { SvelteSet } from 'svelte/reactivity';
import { marks, type Recording } from '../../lib/api';

/** Recordings that were deleted together, by the one name their removal goes by: the names of all of them. */
export const batches = new SvelteSet<string>();
export const idOf = (r: Recording) => `recording/${r.id}`;
/** Off the screen, by itself or with others, whether or not the server knows yet. */
export const isGone = (r: Recording): boolean =>
  marks.gone(idOf(r)) || [...batches].some((b) => b.split(' ').includes(idOf(r)) && marks.gone(b));
