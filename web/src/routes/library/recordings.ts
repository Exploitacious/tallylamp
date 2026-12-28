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
import { ask } from '../../lib/series/ask';
import { menu, type MenuItems } from '../../lib/ui';
import { keepFor, keepSaid, mustSays } from '../../lib/format/choices';
import { begun } from '../../lib/record';
import { batches, idOf } from './batches.svelte';
import { setSeen } from '../../lib/api/acts';
import { asked, later, laterData } from '../../lib/api/later';
import { read } from '../../lib/holds.svelte';
import { remove as takeAway } from '../../lib/api/turns';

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
/** What a person can change of a recording: a removal that waits is not carried out over that. */
const asChosen = (r: Recording) => [r.start, r.stop, !!r.must, !!r.keep, r.goAfter ?? 0].join();
/** The list that says so, which the page itself need not have read: the library brings its rows along. */
const anew = () => data.recordings().refresh();
/** While a removal of these waits (`Removal.moved`): `gone` they are, or one was changed, and then `left` is said. */
function movedOf(list: Recording[], left: string): () => string | undefined {
  return () =>
    read(data.recordings(), (all) => {
      const now = list.map((r) => all.find((x) => x.id === r.id));
      if (now.some((x, i) => x && asChosen(x) !== asChosen(list[i]!))) return left;
      return now.every((x) => !x) ? '' : undefined;
    });
}

const opened = async (of: { channel: string; card: Card }): Promise<boolean> =>
  of.card.lock !== 'shut' || asked({ code: 'locked', message: '', key: of.channel }, 'DELETE', undefined);

/** What it is called in a sentence: one of a locked channel goes by that. */
const named = (r: Recording) => (r.card.lock === 'shut' ? `something on ${channelOf(r)}` : r.card.title);

/** Set, and nothing of it is here: it is canceled, not deleted. */
const unbegun = (r: Recording) => ['scheduled', 'waiting', 'recording'].includes(r.state) && !begun(r);

/** Deletes with a way back: what is on the disk goes when the chance to undo has passed. */
export async function remove(r: Recording): Promise<void> {
  if (!(await opened(r))) return;
  const what = named(r);
  takeAway({
    id: idOf(r),
    say: unbegun(r)
      ? `${what.charAt(0).toUpperCase()}${what.slice(1)} won't be recorded.` // "Something on …" starts the sentence
      : r.state === 'missed'
        ? `Removing ${what}.`
        : `Deleting the recording of ${what}.`,
    send: (o) => later.removeRecording(r.id, o),
    stale: STALE,
    anew,
    moved: movedOf(
      [r],
      `${what.charAt(0).toUpperCase()}${what.slice(1)} was changed meanwhile, so it was not deleted.`,
    ),
  });
}
/** The same for several at once, such as every episode that was watched. */
export async function removeAll(list: Recording[], what: string): Promise<void> {
  const shut = list.find((r) => r.card.lock === 'shut');
  if (shut && !(await opened(shut))) return;
  const id = list.map(idOf).join(' ');
  batches.add(id);
  takeAway({
    id,
    say: `Deleting ${list.length === 1 ? '1 episode' : `${list.length} episodes`} of ${what}.`,
    send: async (o) => {
      for (const r of list)
        await later.removeRecording(r.id, o).catch((err: unknown) => {
          // Somebody else was quicker with this one: the others are still to go.
          if (!(err instanceof ApiError && err.status === 404)) throw err;
        });
    },
    stale: STALE,
    anew,
    moved: movedOf(list, `An episode of ${what} was changed meanwhile, so none of them was deleted.`),
  });
}
async function hold(r: Recording, yes: boolean): Promise<void> {
  try {
    await ask.keep(r.id, yes);
    invalidate(...STALE);
    notices.say(yes ? 'Kept until someone deletes it.' : 'It will be deleted automatically.', { kind: 'good' });
  } catch (err) {
    notices.fail(err);
  }
}
/** Whether it was ended: a locked one needs the PIN. */
export async function endSeries(s: Series): Promise<boolean> {
  if (!(await opened(s))) return false;
  takeAway({
    id: `series/${s.id}`,
    say: `${s.rule.minutes ? s.title : `New episodes of ${s.title}`} won't be recorded anymore. What was recorded stays.`,
    send: (o) => later.endSeries(s.id, o),
    stale: STALE,
    anew: () => laterData.series().refresh(),
    moved: () =>
      read(laterData.series(), (all) => {
        const now = all.find((x) => x.id === s.id);
        if (!now) return '';
        const same = JSON.stringify(now.rule) === JSON.stringify(s.rule);
        return same ? undefined : `The rule of ${s.title} was changed meanwhile, so it was not ended.`;
      }),
  });
  return true;
}

async function change(r: Recording, what: Partial<RecordRequest>, say: string): Promise<void> {
  try {
    const now = await later.saveRecording(r.id, {
      channel: r.channel,
      start: r.start,
      stop: r.stop,
      title: r.card.title,
      fromReel: false,
      must: r.must ?? false,
      ...what,
    });
    invalidate(...STALE);
    // Taking priority, or giving it up, moves who has that hour: then the server says who does.
    const clashes = now.warn ? ` ${now.say}` : '';
    notices.say(say + clashes, { kind: now.warn ? 'warn' : 'good', stay: 9000 }); // not read in the usual time
  } catch (err) {
    notices.fail(err);
  }
}
/** Ends it now, by the clock of the house. What there is so far is kept. */
export function stopNow(r: Recording): void {
  later.stopRecording(r.id).then(
    ({ secs }) => {
      invalidate(...STALE);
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
      run: () => void setAge(r, o.value),
    })),
    { at: { x: innerWidth / 2, y: innerHeight / 2 }, title: 'Auto-delete' },
  );
}
async function setAge(r: Recording, days: number): Promise<void> {
  try {
    const now = await later.goAfter(r.id, days);
    invalidate(...STALE);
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
  return [
    r.state === 'recording' && { label: 'Watch live', icon: 'tv', run: () => play({ key: r.channel }) },
    r.state === 'recording' && { label: 'Watch from beginning', icon: 'play', run: () => startOver(c) },
    own && { label: part ? 'Resume' : 'Play', icon: 'play', run: () => playCard(c) },
    own && part && { label: 'Start over', icon: 'restart', run: () => startOver(c) },
    own && {
      label: marks.seen(c) ? 'Mark as unwatched' : 'Mark as watched',
      icon: 'check',
      run: () => setSeen(c.key, !marks.seen(c), c.title),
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
    grown && series && { label: 'Stop recording this series', icon: 'loop', run: () => void endSeries(series) },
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
}
