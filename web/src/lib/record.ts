import { openSeries } from '../series/open';
import { api, data, invalidate, notices, session, type Card, type Recording } from './api';
import { later } from './api/later';
import { clock } from './clock.svelte';

/**
 * Recording from a card: a program, every episode of it, or a game. And a program saved for later, which is here so that it is no
 * file of its own for the first script to name.
 */
const STALE = ['recordings', 'series', 'library', 'program', 'events'];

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
    const how =
      rec.state === 'recording' ? 'is being recorded' : rec.state === 'scheduled' ? 'will be recorded' : 'is saved';
    notices.say(`${c.title} ${how}.`, {
      kind: 'good',
      // Only an adult may delete a recording, so only an adult is offered a way back.
      action: session.kid ? undefined : { label: 'Undo', run: () => void unrecord(rec) },
    });
    if (rec.clash) notices.say(rec.clash, { kind: 'warn' });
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
    await later.record({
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
    notices.say(`${e.title} will be recorded.`, { kind: 'good' });
  } catch (err) {
    notices.fail(err);
  }
}

/** Programs saved for later: a channel and a start. What waits for this loads with whoever offers it. */
export const programKey = (channel: string, start: number) => `${channel}@${start}`;

const LISTED = ['library', 'program', 'search', 'watchlist'];

export async function saveProgram(channel: string, start: number, title: string, save: boolean): Promise<boolean> {
  const key = programKey(channel, start);
  try {
    await (save ? later.saveProgram(key) : later.removeProgram(key));
    invalidate(...LISTED);
    void data.library().refresh();
    notices.say(save ? `Added ${title} to your watchlist.` : `Removed ${title} from your watchlist.`, {
      kind: save ? 'good' : 'info',
      action: { label: 'Undo', run: () => void saveProgram(channel, start, title, !save) },
    });
    return true;
  } catch (err) {
    notices.fail(err);
    return false;
  }
}
