import { data, invalidate, notices, session, type Recording, type RecordRequest } from '../lib/api';
import { later } from '../lib/api/later';
import { cancelOf, covers } from '../lib/guide/covers';
import { programs } from '../lib/guide/programs.svelte';
import { gameKey, toldRecording } from '../lib/record';
import { clockTime, span as length } from '../lib/format/time';
import { calledOf } from '../lib/format/words';
import type { Program } from '../lib/api/model';
import { player } from '../lib/player';
import type { MenuItems } from '../lib/ui';
import { stage } from './stage.svelte';

/** Recording from the player: what is on, every episode of it, or a part of what was. */
export function running(list: Recording[] | undefined): Recording | undefined {
  const c = player.card;
  const now = c && list?.filter((r) => r.state === 'recording' && (r.channel === c.key || r.channel === c.title));
  // The one that keeps what is on screen, before one that keeps a stretch of it or of something else.
  return now?.find(keepsIt) ?? now?.[0];
}
/** It keeps all of the program that is on screen, or nobody can say which that is. */
const keepsIt = (r: Recording) => !player.program || ['own', 'all'].includes(covers(r, player.program) ?? '');
/** It is recording, and only a stretch of that program. */
export const partOnly = (r: Recording) => !!player.program && covers(r, player.program) === 'part';
/** Not between two channels: what is on by then is the one before. */
export const canRecord = () =>
  !!session.features?.recording &&
  !!player.session?.live &&
  player.session.kind !== 'recording' &&
  player.session.card === player.card;

const h24 = () => session.prefs.clock24;

function send(r: RecordRequest): void {
  later.record(r).then(
    (rec) => {
      // It can be stopped from this moment on, not from when the list has been read again.
      data.recordings().patch((all) => [rec, ...all.filter((x) => x.id !== rec.id)]);
      invalidate('recordings', 'library');
      toldRecording(rec, undefined, r.event ? gameKey(r.event) : undefined);
    },
    (err: unknown) => notices.fail(err),
  );
}
/** What was on when the menu was made: by the press the next program, or another channel, may be. */
function program(key: string, title: string, p: Program | undefined, series: boolean): void {
  send({
    channel: key,
    // From what is here of it, by the clock of the house. Without a guide there is no end to go by: two hours, or until it is stopped.
    start: 0,
    stop: p?.e ?? 0,
    title,
    fromReel: true,
    ...(key.startsWith('e:') ? { event: key } : {}),
    ...(series ? { series: true } : {}),
  });
}
/** Ends it now, which is the house's now, and says what there is of it. */
export function stopRecording(r: Recording): void {
  later.stopRecording(r.id).then(
    ({ secs }) => {
      invalidate('recordings', 'library');
      const what = calledOf(r.card, h24());
      if (secs) notices.say(`Saved ${length(secs)} of ${what} to your recordings.`, { kind: 'good' });
      else notices.say(`Nothing was recorded yet, so ${what} wasn't saved.`);
    },
    (err: unknown) => notices.fail(err),
  );
}
export function recordMenu(now: Recording | undefined): MenuItems {
  const p = player.program;
  const live = player.live;
  if (!live) return [];
  const from = p && Math.max(p.s, live.windowStart);
  const key = player.session!.key;
  const title = p?.t ?? player.card?.title ?? '';
  const late = p && p.s < live.windowStart - 60;
  const whole = !!now && keepsIt(now);
  const on = { key, name: player.card?.title ?? '' };
  // Another booking than the program's own goes by its name, in quotes.
  const called = now && calledOf(now.card, h24());
  const named = now && (p && covers(now, p) !== 'own' ? `“${called}”` : called);
  return [
    !whole && {
      label: p ? `Record ${p.t}` : 'Record from now',
      icon: 'record',
      note:
        p && from
          ? // The recorder runs on by the End late minutes, which give way to another recording: the program's end is what is sure.
            `${late ? 'From' : 'From the beginning,'} ${clockTime(from, h24())} until the program ends at ${clockTime(p.e, h24())}, plus End late time`
          : 'For 2 hours, or until you stop it',
      run: () => program(key, title, p, false),
    },
    now &&
      !session.kid && {
        label: `${now.since ? 'Stop' : 'Cancel'} recording ${named}`,
        icon: 'stop',
        note: now.since
          ? `Until ${clockTime(now.until || now.stop, h24())}. What's recorded so far is kept`
          : 'Waiting for video',
        run: () => stopRecording(now),
      },
    // Stretches of this program that are booked for later.
    ...(!whole && p && !session.kid
      ? programs()
          .partsOf(on.key, p)
          .filter((r) => r.id !== now?.id)
          .map((r) => {
            const c = cancelOf(r, p, h24());
            const run = () => void programs().unrecord(on, p, r);
            return { label: c.label, icon: 'close' as const, ...(c.note ? { note: c.note } : {}), run };
          })
      : []),
    p && !key.startsWith('e:')
      ? { label: 'Record series', icon: 'loop', run: () => program(key, title, p, true) }
      : undefined,
    {
      label: 'Save a clip',
      icon: 'reel',
      note: 'Choose a start and end time',
      run: () => (stage.panel = 'keep'),
    },
  ];
}
