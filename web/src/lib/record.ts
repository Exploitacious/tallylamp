import { openSeries } from '../series/open';
import { api, data, invalidate, marks, notices, session, type Card, type Recording } from './api';
import { later } from './api/later';
import { inTurn, queue, takeBack, tell } from './api/turns';
import { clock } from './clock.svelte';
import { read, standsWhile } from './holds.svelte';

/**
 * Recording from a card: a program, every episode of it, or a game. And a program saved for later, which is here so that it is no
 * file of its own for the first script to name.
 */
const STALE = ['recordings', 'series', 'library', 'program', 'events'];

/**
 * What came of asking for a recording, in the server's words: it alone knows whether something else has that hour, or the
 * provider connection. `undo` is offered to an adult (only one may delete a recording), and only for what this press made.
 * `about` is what was pressed: canceled or deleted later, the sentence goes.
 */
export function toldRecording(r: Recording, undo?: () => void, about = recordKey(r.channel, r.start)): void {
  const note = notices.say(r.say ?? 'Added to your recordings.', {
    about: [about, `recording/${r.id}`],
    kind: r.warn ? 'warn' : 'good',
    // A conflict is three sentences.
    stay: r.warn ? 12_000 : undefined,
    action: undo && !session.kid && !r.had ? { label: 'Undo', run: undo } : undefined,
  });
  standsWhile(note, stillBooked(r));
}

/** Of a booking, what only a person's press changes (its stamp has the rest), and whether it lost its time. */
const asBooked = (r: Recording) => [r.start, r.stop, !!r.must, !!r.clash, r.stamp].join();
const coming = (r: Recording) => r.state === 'scheduled' || r.state === 'recording' || r.state === 'waiting';
/** It is on the list as the press left it: not taken off, changed, or ended by somebody else. */
const stillBooked = (made: Recording) => () =>
  read(data.recordings(), (all) => {
    const now = all.find((r) => r.id === made.id);
    return !!now && (coming(now) || !coming(made)) && asBooked(now) === asBooked(made);
  });

/**
 * What became of one that is planned: what every mark of it shows and says. The server says the same of a game. `part` and
 * `parting`: only a stretch of the program is booked (guide/covers.ts), which is coming or being recorded.
 */
export type RecordState = 'scheduled' | 'recording' | 'waiting' | 'conflict' | 'part' | 'parting';
export function stateOfRecording(r: Recording): RecordState {
  // Nothing of it is coming in yet: it is not being recorded, whatever it is called.
  if (r.state === 'waiting' || (r.state === 'recording' && !r.since)) return 'waiting';
  if (r.clash) return 'conflict';
  return r.state === 'recording' ? 'recording' : 'scheduled';
}

/** Something of it is kept already. Before that, taking it away cancels and there is nothing to delete or to keep. */
export const begun = (r: Recording | undefined): boolean =>
  r?.state === 'recording' ? !!r.since : r?.state === 'waiting' && !!r.card.inHouse;

const WORDS: Record<RecordState, string> = {
  scheduled: 'Will be recorded',
  recording: 'Recording',
  waiting: 'Waiting to record',
  conflict: 'Recording conflict',
  part: 'Part will be recorded',
  parting: 'Part is being recorded',
};
/** What is said beside one that is set, where a button says what a press would do. Nothing where nothing is planned. */
export const recordingWords = (s: RecordState | undefined): string => (s ? WORDS[s] : '');

/** What the writes that set or cancel one recording are about, so that they keep their turn: a program, or a game. */
export const recordKey = (channel: string, start: number) => `rec/${channel}@${start}`;
export const gameKey = (event: string) => `rec/${event}`;

/** Every episode of it: the form opens with what is known. A program's card goes by its channel. */
export const recordShow = (c: Card): void =>
  openSeries({ title: c.title, start: c.starts ?? c.on?.start, channel: { ...c, title: c.sub ?? '' } });

/** A card says when it starts; when it ends is asked first. */
export async function recordProgram(c: Card): Promise<void> {
  const start = c.starts ?? c.on?.start ?? 0;
  try {
    const stop = c.on?.start === start ? c.on.stop : (await api.program(c.key, start)).program.e;
    const about = recordKey(c.key, start);
    const turn = queue(about, () =>
      later.record({ channel: c.key, start, stop, title: c.title, fromReel: start <= clock.now() }),
    );
    const rec = await turn.done;
    invalidate(...STALE);
    // Canceled while it was on its way: that press speaks.
    if (turn.latest()) toldRecording(rec, () => void unrecord(rec, about), about);
  } catch (err) {
    notices.fail(err);
  }
}
async function unrecord(r: Recording, about: string): Promise<void> {
  try {
    await inTurn(about, () => later.removeRecording(r.id, r.stamp));
    invalidate(...STALE);
  } catch (err) {
    notices.fail(err);
  }
}

/** Games run long, so it goes on for half an hour after the end that is expected. */
export async function recordEvent(e: { key: string; title: string; begins: number; ends?: number }): Promise<void> {
  const start = e.begins || clock.now();
  try {
    const about = gameKey(e.key);
    const turn = queue(about, () =>
      later.record({
        channel: e.key,
        start,
        stop: e.ends || start + 3 * 3600,
        title: e.title,
        padStart: 2,
        padStop: 30,
        fromReel: false,
        event: e.key,
      }),
    );
    const rec = await turn.done;
    invalidate(...STALE);
    if (turn.latest()) toldRecording(rec, () => void unrecord(rec, about), about);
  } catch (err) {
    notices.fail(err);
  }
}

/** Programs saved for later: a channel and a start. What waits for this loads with whoever offers it. */
export const programKey = (channel: string, start: number) => `${channel}@${start}`;

const LISTED = ['library', 'program', 'search', 'watchlist'];

/**
 * Saved or taken off like any other mark: shown at once everywhere, sent in its turn, and only the press that stands says so
 * and offers Undo. False when the server did not take it; nothing when another press followed.
 */
export async function saveProgram(
  channel: string,
  start: number,
  title: string,
  save: boolean,
): Promise<boolean | undefined> {
  const key = programKey(channel, start);
  const changed = () => void data.library().refresh();
  let press = '';
  const send = async () => (await (save ? later.saveProgram(key) : later.removeProgram(key))).undo;
  const ok = await marks.set('listed', key, save, send, LISTED, (id) => (press = id as string));
  if (ok !== false) changed();
  if (!ok) return ok;
  // Undo takes back this press alone: a removal comes back with the date it had, also one that could not be saved anew.
  const back = async () => {
    if (await takeBack(press, [{ mark: 'listed', key, back: !save }], LISTED)) changed();
  };
  const words = save ? `Added ${title} to your watchlist.` : `Removed ${title} from your watchlist.`;
  tell(words, press ? () => void back() : undefined, [`listed/${key}`], save ? 'good' : undefined);
  return true;
}
