import { play, playCard, startOver } from '../../lib/actions';
import {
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
import { keepFor, keepSaid } from '../../lib/format/choices';
import { batches, idOf } from './batches.svelte';
import { setSeen } from '../../lib/api/acts';
import { asked, later } from '../../lib/api/later';

export { idOf, isGone } from './batches.svelte';

/** What can be done with a recording, in the words of the state it is in. */
const STALE = ['recordings', 'series', 'library', 'home', 'program'];
/** "1 h", and of one that misses something what is here: "18 sec of 1 h". */
export function lengthOf(r: Recording): string {
  const all = span(r.stop - r.start);
  if (r.state !== 'partial' || r.secs === undefined) return all;
  return `${r.secs < 60 ? `${r.secs} sec` : span(r.secs)} of ${all}`;
}
export const channelOf = (r: Recording) => r.channelName ?? r.card.sub ?? '';

/**
 * What is deleted is sent when the chance to undo it has passed, and nobody expects the pad then, or is there any more: for a locked
 * one it comes at the press. The PIN is for the channel, which is good for all that was recorded on it.
 */
const opened = async (of: { channel: string; card: Card }): Promise<boolean> =>
  of.card.lock !== 'shut' || asked({ code: 'locked', message: '', key: of.channel }, 'DELETE', undefined);

/** What it is called in a sentence: one of a locked channel goes by that. */
const named = (r: Recording) => (r.card.lock === 'shut' ? `something on ${channelOf(r)}` : r.card.title);

/** Deletes with a way back: what is on the disk goes when the chance to undo has passed. */
export async function remove(r: Recording): Promise<void> {
  if (!(await opened(r))) return;
  const what = named(r);
  marks.remove({
    id: idOf(r),
    say:
      r.state === 'scheduled' || r.state === 'waiting'
        ? `${what} will not be recorded.`
        : r.state === 'missed'
          ? `${what} is off the list.`
          : `The recording of ${what} is deleted.`,
    send: (o) => later.removeRecording(r.id, o),
    stale: STALE,
  });
}
/** The same for several at once, such as every episode that was watched. */
export async function removeAll(list: Recording[], what: string): Promise<void> {
  const shut = list.find((r) => r.card.lock === 'shut');
  if (shut && !(await opened(shut))) return;
  const id = list.map(idOf).join(' ');
  batches.add(id);
  marks.remove({
    id,
    say: `${list.length === 1 ? 'One episode' : `${list.length} episodes`} of ${what} ${list.length === 1 ? 'is' : 'are'} deleted.`,
    send: async (o) => {
      for (const r of list) await later.removeRecording(r.id, o);
    },
    stale: STALE,
  });
}
async function hold(r: Recording, yes: boolean): Promise<void> {
  try {
    await ask.keep(r.id, yes);
    invalidate(...STALE);
    notices.say(yes ? 'It stays until somebody deletes it.' : 'It goes when its time comes.', { kind: 'good' });
  } catch (err) {
    notices.fail(err);
  }
}
/** Whether it was ended: a locked one needs the PIN. */
export async function endSeries(s: Series): Promise<boolean> {
  if (!(await opened(s))) return false;
  marks.remove({
    id: `series/${s.id}`,
    say: `${s.rule.minutes ? s.title : `New episodes of ${s.title}`} ${s.rule.minutes ? 'is' : 'are'} not recorded anymore. What is here stays.`,
    send: (o) => later.endSeries(s.id, o),
    stale: STALE,
  });
  return true;
}

async function change(r: Recording, what: Partial<RecordRequest>, say: string): Promise<void> {
  try {
    await later.saveRecording(r.id, {
      channel: r.channel,
      start: r.start,
      stop: r.stop,
      title: r.card.title,
      padStart: 0,
      padStop: 0,
      fromReel: false,
      must: r.must ?? false,
      ...what,
    });
    invalidate(...STALE);
    notices.say(say, { kind: 'good' });
  } catch (err) {
    notices.fail(err);
  }
}
/** Ends it now, by the clock of the house. What there is so far is kept. */
export function stopNow(r: Recording): void {
  later.stopRecording(r.id).then(
    ({ secs }) => {
      invalidate(...STALE);
      if (secs) notices.say(`Kept ${span(secs)} of ${named(r)}.`, { kind: 'good' });
      else notices.say(`Nothing had come in yet, so nothing of ${named(r)} is kept.`);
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
    { at: { x: innerWidth / 2, y: innerHeight / 2 }, title: 'Delete by itself' },
  );
}
async function setAge(r: Recording, days: number): Promise<void> {
  try {
    const now = await later.goAfter(r.id, days);
    invalidate(...STALE);
    notices.say(now.goes ? `${now.goes}.` : 'It stays until somebody deletes it.', { kind: 'good' });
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
    r.state === 'recording' && { label: 'Watch it live', icon: 'tv', run: () => play({ key: r.channel }) },
    r.state === 'recording' && { label: 'Watch from the start', icon: 'play', run: () => startOver(c) },
    own && { label: part ? 'Resume' : 'Play', icon: 'play', run: () => playCard(c) },
    own && part && { label: 'Start over', icon: 'restart', run: () => startOver(c) },
    own && {
      label: marks.seen(c) ? 'Mark as not watched' : 'Mark as watched',
      icon: 'check',
      run: () => setSeen(c.key, !marks.seen(c), c.title),
    },
    grown &&
      own &&
      !!(r.goes || r.keep) && {
        label: r.keep ? 'Let it go in its turn' : 'Keep this one',
        icon: 'lock',
        run: () => void hold(r, !r.keep),
      },
    grown &&
      own &&
      !r.series &&
      !r.keep && {
        label: 'Delete by itself',
        icon: 'clock',
        note: keepSaid(r.goAfter ?? 0),
        // Once the first menu has gone.
        run: () => void setTimeout(() => chooseAge(r)),
      },
    grown && null,
    grown &&
      r.state === 'scheduled' && {
        label: r.must ? 'Give way to whoever is watching' : 'Record it whoever is watching',
        icon: r.must ? 'people' : 'lock',
        run: () =>
          void change(
            r,
            { must: !r.must },
            r.must ? 'If somebody is watching then, they win.' : 'It takes the line when it starts. Places are kept.',
          ),
      },
    grown && r.state === 'recording' && { label: 'Stop and keep', icon: 'stop', run: () => stopNow(r) },
    grown && series && { label: 'Stop recording this series', icon: 'loop', run: () => void endSeries(series) },
    grown && {
      label:
        r.state === 'scheduled' || r.state === 'waiting'
          ? 'Cancel this recording'
          : r.state === 'missed'
            ? 'Take off the list'
            : r.state === 'recording'
              ? 'Stop and delete'
              : 'Delete',
      icon: r.state === 'scheduled' || r.state === 'missed' ? 'close' : 'trash',
      run: () => void remove(r),
    },
  ];
}
