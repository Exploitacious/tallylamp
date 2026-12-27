import { openSeries } from '../series/open';
import { api, data, invalidate, notices, session, type Card, type Recording } from './api';
import { later } from './api/later';
import { clock } from './clock.svelte';

/**
 * Recording from a card: a program, every episode of it, or a game. And a program saved for later, which is here so that it is no
 * file of its own for the first script to name.
 */
const STALE = ['recordings', 'series', 'library', 'program', 'events'];

/**
 * What came of asking for a recording, in the server's words: it alone knows whether something else has that hour, or the
 * provider connection. `undo` is offered to an adult (only one may delete a recording), and only for what this press made.
 */
export function toldRecording(r: Recording, undo?: () => void): void {
  notices.say(r.say ?? 'Added to your recordings.', {
    kind: r.warn ? 'warn' : 'good',
    // A conflict is three sentences.
    stay: r.warn ? 12_000 : undefined,
    action: undo && !session.kid && !r.had ? { label: 'Undo', run: undo } : undefined,
  });
}

/** What is said beside one that is set, where a button says what a press would do. */
export function recordingWords(r: Recording | undefined, on: boolean): string {
  if (r?.state === 'waiting') return 'Waiting to record';
  if (r?.clash) return 'Recording conflict';
  return on ? 'Recording' : 'Will be recorded';
}

/** Every episode of it: the form opens with what is known. A program's card goes by its channel. */
export const recordShow = (c: Card): void =>
  openSeries({ title: c.title, start: c.starts ?? c.on?.start, channel: { ...c, title: c.sub ?? '' } });

/** A card says when it starts; when it ends is asked first. */
export async function recordProgram(c: Card): Promise<void> {
  const start = c.starts ?? c.on?.start ?? 0;
  try {
    const stop = c.on?.start === start ? c.on.stop : (await api.program(c.key, start)).program.e;
    const rec = await later.record({ channel: c.key, start, stop, title: c.title, fromReel: start <= clock.now() });
    invalidate(...STALE);
    toldRecording(rec, () => void unrecord(rec));
  } catch (err) {
    notices.fail(err);
  }
}
async function unrecord(r: Recording): Promise<void> {
  try {
    await later.removeRecording(r.id);
    invalidate(...STALE);
  } catch (err) {
    notices.fail(err);
  }
}

/** Games run long, so it goes on for half an hour after the end that is expected. */
export async function recordEvent(e: { key: string; title: string; begins: number; ends?: number }): Promise<void> {
  const start = e.begins || clock.now();
  try {
    const rec = await later.record({
      channel: e.key,
      start,
      stop: e.ends || start + 3 * 3600,
      title: e.title,
      padStart: 2,
      padStop: 30,
      fromReel: false,
      event: e.key,
    });
    invalidate(...STALE);
    toldRecording(rec, () => void unrecord(rec));
  } catch (err) {
    notices.fail(err);
  }
}

/** Programs saved for later: a channel and a start. What waits for this loads with whoever offers it. */
export const programKey = (channel: string, start: number) => `${channel}@${start}`;

const LISTED = ['library', 'program', 'search', 'watchlist'];

/** `undone` is told when Undo has put a removed one back: with the date it had, also one that could not be saved anew. */
export async function saveProgram(
  channel: string,
  start: number,
  title: string,
  save: boolean,
  undone?: (saved: boolean) => void,
): Promise<boolean> {
  const key = programKey(channel, start);
  const changed = () => {
    invalidate(...LISTED);
    void data.library().refresh();
  };
  try {
    let press = '';
    if (save) await later.saveProgram(key);
    else press = (await later.removeProgram(key)).undo;
    changed();
    const back = async () => {
      if (save) {
        if (await saveProgram(channel, start, title, false)) undone?.(false);
        return;
      }
      try {
        await api.undo(press);
        undone?.(true);
        changed();
      } catch (err) {
        notices.fail(err);
      }
    };
    notices.say(save ? `Added ${title} to your watchlist.` : `Removed ${title} from your watchlist.`, {
      kind: save ? 'good' : 'info',
      action: { label: 'Undo', run: () => void back() },
    });
    return true;
  } catch (err) {
    notices.fail(err);
    return false;
  }
}
