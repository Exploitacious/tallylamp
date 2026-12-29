import type { Recording } from '../api';
import { clockRange } from '../format/time';
import { begun, stateOfRecording, type RecordState } from '../record';

/**
 * What a recording keeps of a program or a game, and the words for one that is not simply that program's own. The server goes
 * by the same rule (internal/model/covers.go).
 */
export interface Stretch {
  s: number;
  e: number;
  t: string;
  /** Of a game, its key: what was asked for it is its own, whatever the hours. */
  event?: string;
}
/** `own`: that very program. `all`: all of it, booked for something else or for more. `part`: never shown as all of it. */
export type Cover = 'own' | 'all' | 'part';

/** The same name, however somebody typed it. */
export const sameName = (a: string, b: string): boolean => a === b || a.toLowerCase() === b.toLowerCase();

export function covers(r: Recording, p: Stretch): Cover | undefined {
  if (p.event && r.event === p.event) return 'own';
  const both = Math.min(p.e, r.stop) - Math.max(p.s, r.start);
  if (both <= 0) return undefined;
  // What a guide is off by at most: this much may be missing from a recording that still keeps all of it.
  const off = Math.min(300, (p.e - p.s) / 10);
  const missing = p.e - p.s - both;
  const extra = r.stop - r.start - both;
  // Asked for as this very program, by its name and its end: also when it began late. Hours that somebody chose and
  // called after it are not (the server says which).
  const called = sameName(r.card.title, p.t);
  if (r.ofProgram && called && r.start >= p.s - off && Math.abs(r.stop - p.e) <= off) return 'own';
  // Of the same hours it is still somebody's own booking where it goes by another name: what cancels it says which.
  const same = r.ofProgram || called || r.card.lock === 'shut';
  if (missing <= off) return extra <= off && same ? 'own' : 'all';
  // It sticks out over one end by what a guide is off by: that is its neighbor.
  return extra > 0 && both <= off ? undefined : 'part';
}

/** What the mark of a program says of a booking that keeps a part of it. */
export function partState(r: Recording): RecordState {
  const state = stateOfRecording(r);
  return state === 'recording' ? 'parting' : state === 'conflict' ? state : 'part';
}

/** A running one goes on to where the recorder lets go, its extra minutes included. */
const endOf = (r: Recording) => r.until || r.stop;

/** A locked one keeps its name to itself. */
const named = (r: Recording) => (r.card.lock === 'shut' ? 'Another recording' : `“${r.card.title}”`);

/** What a booking does at some hours: "“All night” will record 1:00 to 7:00 AM". */
function says(r: Recording, from: number, to: number, h24: boolean): string {
  const when = clockRange(from, to, h24);
  const state = stateOfRecording(r);
  if (state === 'conflict') return `${named(r)} has a recording conflict for ${when}`;
  const does = state === 'recording' ? 'is recording' : state === 'waiting' ? 'is waiting to record' : 'will record';
  return `${named(r)} ${does} ${when}`;
}
/** "“Last fifteen minutes” will record 4:45 to 5:00 AM of this." */
export const partSaid = (r: Recording, p: Stretch, h24: boolean): string =>
  `${says(r, Math.max(p.s, r.start), Math.min(p.e, endOf(r)), h24)} of this.`;
/** Of one that keeps all of it and is not the program's own, where only a button that names it says so: by what hours. */
export const otherSaid = (r: Recording, p: Stretch, h24: boolean): string | undefined =>
  covers(r, p) === 'own' ? undefined : `${says(r, r.start, endOf(r), h24)}.`;

/** The press that takes a booking away is named by what goes: another one than the program's own, with its times. */
export function cancelOf(r: Recording, p: Stretch, h24: boolean): { label: string; note: string | undefined } {
  const does = begun(r) ? 'Stop and delete' : 'Cancel';
  const own = covers(r, p) === 'own';
  return {
    label: own || r.card.lock === 'shut' ? `${does} recording` : `${does} ${named(r)}`,
    note: own ? undefined : clockRange(r.start, endOf(r), h24),
  };
}

/** What is said once it has gone, where it was not the program's own. */
export function canceledSaid(r: Recording, p: Stretch, h24: boolean): string | undefined {
  if (covers(r, p) === 'own') return undefined;
  return `${begun(r) ? 'Deleted' : 'Canceled'} ${named(r)}, ${clockRange(r.start, endOf(r), h24)}.`;
}
