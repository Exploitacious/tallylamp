import { play, playCard, startOver } from '../../lib/actions';
import {
  ApiError,
  data,
  invalidate,
  marks,
  notices,
  session,
  type Card,
  type Recording,
  type RecordRequest,
  type Series,
} from '../../lib/api';
import { span } from '../../lib/format/time';
import { calledOf } from '../../lib/format/words';
import { seriesName } from '../../lib/series/shelf';
import { read } from '../../lib/holds.svelte';
import { ask } from '../../lib/series/ask';
import { menu, type MenuItems } from '../../lib/ui';
import { keepFor, keepSaid, mustSays } from '../../lib/format/choices';
import { begun } from '../../lib/record';
import { batches, idOf } from './batches.svelte';
import { setSeen } from '../../lib/api/acts';
import { asked, later, laterData } from '../../lib/api/later';
import { followed, remove as takeAway, since } from '../../lib/api/turns';

export { idOf, isGone } from './batches.svelte';

/** What can be done with a recording, in the words of the state it is in. */
const STALE = ['recordings', 'series', 'library', 'home', 'program'];
/** "1 h", and of one that misses something what is here: "18 sec of 1 h". */
export function lengthOf(r: Recording): string {
  const all = span(r.stop - r.start);
  if (r.state !== 'partial' || r.secs === undefined) return all;
  return `${r.secs < 60 ? `${r.secs} seconds` : span(r.secs)} of ${all}`;
}
export const channelOf = (r: Recording) => r.channelName ?? r.card.sub ?? '';

/**
 * What is deleted is sent when the chance to undo it has passed, and nobody expects the pad then, or is there any more: for a locked
 * one it comes at the press. The PIN is for the channel, which is good for all that was recorded on it.
 */
const opened = async (of: { channel: string; card: Card }): Promise<boolean> =>
  of.card.lock !== 'shut' || asked({ code: 'locked', message: '', key: of.channel }, 'DELETE', undefined);

/** What it is called in a sentence and over its menu: with its hour where its name is its channel's. */
export const nameOf = (r: Recording): string => calledOf(r.card, session.prefs.clock24);
/** One of a locked channel goes by that. */
const named = (r: Recording) => (r.card.lock === 'shut' ? `something on ${channelOf(r)}` : nameOf(r));
/** The same where it starts a sentence. */
const Named = (r: Recording) => named(r).replace(/^./, (first) => first.toUpperCase());
/** The recording as the library on screen has it: a menu was made of it a while ago. */
const nowOf = (r: Recording) =>
  data
    .library()
    .peek()
    ?.recordings?.find((x) => x.id === r.id);
/** Gone, begun or over since its menu was made: the lines are of what it was. */
const outdated = (r: Recording) => () =>
  read(data.library(), ({ recordings }) => {
    const now = recordings.find((x) => x.id === r.id);
    if (!now) return `${Named(r)} was removed meanwhile.`;
    return now.state !== r.state || begun(now) !== begun(r) ? `${Named(r)} was changed meanwhile.` : undefined;
  });
/** Ended elsewhere, a line that would end it has nothing left to end. */
export const ended = (s: Series) => () =>
  read(laterData.series(), (all) =>
    all.some((x) => x.id === s.id)
      ? undefined
      : `The rule of ${seriesName(s, session.prefs.clock24)} was ended meanwhile.`,
  );

/** Set, and nothing of it is here: it is canceled, not deleted. */
const unbegun = (r: Recording) => ['scheduled', 'waiting', 'recording'].includes(r.state) && !begun(r);

/** Deletes with a way back: what is on the disk goes when the chance to undo has passed. */
export async function remove(r: Recording): Promise<void> {
  if (!(await opened(r))) return;
  const what = named(r);
  const What = Named(r);
  takeAway({
    id: idOf(r),
    say: unbegun(r)
      ? `${What} won't be recorded.`
      : r.state === 'missed'
        ? `Removing ${what}.`
        : `Deleting the recording of ${what}.`,
    send: (o) => later.removeRecording(r.id, r.stamp, o),
    stale: STALE,
    // The list the page itself need not have read: the library brings its rows along.
    moved: since(
      data.recordings(),
      (all) => all,
      [r],
      () => `${What} was changed meanwhile, so it was not deleted.`,
    ),
  });
}
/** The same for several at once, such as every episode that was watched. */
export async function removeAll(list: Recording[], what: string): Promise<void> {
  const shut = list.find((r) => r.card.lock === 'shut');
  if (shut && !(await opened(shut))) return;
  const id = list.map(idOf).join(' ');
  batches.add(id);
  const episodes = (n: number) => (n === 1 ? '1 episode' : `${n} episodes`);
  const kept = (n: number) =>
    `${episodes(n)} of ${what} ${n === 1 ? 'was' : 'were'} changed meanwhile, so ${n === 1 ? 'it was' : 'they were'} not deleted.`;
  takeAway({
    id,
    say: `Deleting ${episodes(list.length)} of ${what}.`,
    send: async (o) => {
      let changed = 0;
      let failed: unknown;
      // All at once: a page that is being left has no time to wait for one before the next.
      await Promise.all(
        list.map((r) =>
          later.removeRecording(r.id, r.stamp, o).then(
            () => void marks.taken.set(idOf(r), true),
            (err: unknown) => {
              if (err instanceof ApiError && err.code === 'changed') changed++;
              // Somebody else was quicker with one that is gone.
              else if (!(err instanceof ApiError && err.status === 404)) failed = err;
            },
          ),
        ),
      );
      if (failed) throw failed;
      if (changed) throw new ApiError(409, 'changed', kept(changed));
    },
    stale: STALE,
    moved: since(data.recordings(), (all) => all, list, kept),
  });
}
/**
 * Asked for once a write about a recording is on its way. Then: was it taken away or pressed again meanwhile? That press
 * has the word, and a late one about this would follow it.
 */
function overtaken(r: Recording): () => boolean {
  const mine = followed(idOf(r)).at(-1);
  return () => marks.gone(idOf(r)) || followed(idOf(r)).at(-1) !== mine;
}
async function hold(r: Recording, yes: boolean): Promise<void> {
  try {
    const sent = ask.keep(r.id, yes);
    const late = overtaken(r);
    await sent;
    invalidate(...STALE);
    if (late()) return;
    notices.say(yes ? 'Kept until someone deletes it.' : 'It will be deleted automatically.', { kind: 'good' });
  } catch (err) {
    notices.fail(err);
  }
}
/** Whether it was ended: a locked one needs the PIN. */
export async function endSeries(s: Series): Promise<boolean> {
  if (!(await opened(s))) return false;
  const name = seriesName(s, session.prefs.clock24);
  const changed = () => `The rule of ${name} was changed meanwhile, so it was not ended.`;
  takeAway({
    id: `series/${s.id}`,
    say: `${s.rule.minutes ? name : `New episodes of ${s.title}`} won't be recorded anymore. What was recorded stays.`,
    send: (o) => later.endSeries(s.id, s.stamp, o),
    stale: STALE,
    moved: since(laterData.series(), (all) => all, [s], changed),
  });
  return true;
}

async function change(r: Recording, what: Partial<RecordRequest>, say: string): Promise<void> {
  try {
    const sent = later.saveRecording(r.id, {
      channel: r.channel,
      start: 0, // 0 keeps what it has: its hours may have been changed elsewhere since this screen read them
      stop: 0,
      title: r.card.title,
      fromReel: false,
      must: r.must ?? false,
      ...what,
    });
    const late = overtaken(r);
    const now = await sent;
    invalidate(...STALE);
    if (late()) return;
    // Taking priority, or giving it up, moves who has that hour: then the server says who does.
    const clashes = now.warn ? ` ${now.say}` : '';
    notices.say(say + clashes, { kind: now.warn ? 'warn' : 'good', stay: 9000 }); // not read in the usual time
  } catch (err) {
    notices.fail(err);
  }
}
/** Ends it now, by the clock of the house. What there is so far is kept. */
export function stopNow(r: Recording): void {
  const sent = later.stopRecording(r.id);
  const late = overtaken(r);
  sent.then(
    ({ secs }) => {
      invalidate(...STALE);
      if (late()) return;
      if (secs) notices.say(`Saved ${span(secs)} of ${named(r)}.`, { kind: 'good' });
      else notices.say(`Nothing was recorded yet, so ${named(r)} wasn't saved.`);
    },
    (err: unknown) => notices.fail(err),
  );
}

/** After how many days one recording goes by itself. */
function chooseAge(r: Recording): void {
  menu.open(
    keepFor(r.goAfter ?? 0, true).map((o) => ({
      label: o.label,
      checked: (r.goAfter ?? 0) === o.value,
      moved: outdated(r),
      run: () => void setAge(r, o.value),
    })),
    { at: { x: innerWidth / 2, y: innerHeight / 2 }, title: 'Auto-delete' },
  );
}
async function setAge(r: Recording, days: number): Promise<void> {
  // Chosen already by what stands now, which may not be what the menu ticked.
  if (((nowOf(r) ?? r).goAfter ?? 0) === days) return;
  try {
    const sent = later.goAfter(r.id, days);
    const late = overtaken(r);
    const now = await sent;
    invalidate(...STALE);
    if (late()) return;
    notices.say(now.goes ? `${now.goes}.` : 'Kept until someone deletes it.', { kind: 'good' });
  } catch (err) {
    notices.fail(err);
  }
}

export function recordingMenu(r: Recording, series?: Series): MenuItems {
  const c: Card = r.card;
  const grown = !session.kid;
  const own = r.state === 'done' || r.state === 'partial';
  const part = c.progress;
  const seen = marks.seen(c);
  const moved = outdated(r);
  const lines: MenuItems = [
    r.state === 'recording' && { label: 'Watch live', icon: 'tv', run: () => play({ key: r.channel }) },
    r.state === 'recording' && { label: 'Watch from beginning', icon: 'play', run: () => startOver(c) },
    own && { label: part ? 'Resume' : 'Play', icon: 'play', run: () => playCard(c) },
    own && part && { label: 'Start over', icon: 'restart', run: () => startOver(c) },
    own && {
      label: seen ? 'Mark as unwatched' : 'Mark as watched',
      icon: 'check',
      run: () => setSeen(c.key, !seen, nameOf(r)),
    },
    grown &&
      own &&
      !!(r.goes || r.keep) && {
        label: r.keep ? 'Allow auto-delete' : 'Protect from auto-delete',
        icon: 'lock',
        run: () => void hold(r, !r.keep),
      },
    grown &&
      own &&
      !r.series &&
      !r.keep && {
        label: 'Auto-delete',
        icon: 'clock',
        note: keepSaid(r.goAfter ?? 0),
        // Once the first menu has gone.
        run: () => void setTimeout(() => chooseAge(r)),
      },
    grown && null,
    grown &&
      r.state === 'scheduled' && {
        label: r.must ? 'Let viewers keep watching' : 'Record even if someone is watching',
        icon: r.must ? 'people' : 'lock',
        run: () => void change(r, { must: !r.must }, r.must ? 'Anyone watching then keeps their stream.' : mustSays),
      },
    grown && r.state === 'recording' && begun(r) && { label: 'Stop and keep', icon: 'stop', run: () => stopNow(r) },
    grown &&
      series && {
        label: series.rule?.minutes ? 'Stop recording this time slot' : 'Stop recording this series',
        icon: 'loop',
        moved: ended(series),
        run: () => void endSeries(series),
      },
    grown && {
      label: unbegun(r)
        ? 'Cancel recording'
        : r.state === 'missed'
          ? 'Remove from list'
          : r.state === 'recording'
            ? 'Stop and delete'
            : 'Delete',
      icon: unbegun(r) || r.state === 'missed' ? 'close' : 'trash',
      run: () => void remove(r),
    },
  ];
  return lines.map((line) => line && { ...line, moved: line.moved ?? moved });
}
