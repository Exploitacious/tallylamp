import { api, data, invalidate, notices, session, type Recording, type RecordRequest } from '../lib/api';
import { clockTime, span as length } from '../lib/format/time';
import { player } from '../lib/player';
import type { MenuItems } from '../lib/ui';
import { stage } from './stage.svelte';
import { later } from '../lib/api/later';

/** Recording from the player: what is on, every episode of it, or a part of what was. */
export function running(list: Recording[] | undefined): Recording | undefined {
  const c = player.card;
  return c && list?.find((r) => r.state === 'recording' && (r.channel === c.key || r.channel === c.title));
}
/** Not between two channels: what is on by then is the one before. */
export const canRecord = () =>
  !!session.features?.recording &&
  !!player.session?.live &&
  player.session.kind !== 'recording' &&
  player.session.card === player.card;

const h24 = () => session.prefs.clock24;

function send(r: RecordRequest, done: string): void {
  api.record(r).then(
    (rec) => {
      // It can be stopped from this moment on, not from when the list has been read again.
      data.recordings().patch((all) => [rec, ...all.filter((x) => x.id !== rec.id)]);
      invalidate('recordings', 'library');
      notices.say(done, { kind: 'good' });
    },
    (err: unknown) => notices.fail(err),
  );
}
function program(series: boolean): void {
  const p = player.program;
  const key = player.session?.key;
  if (!player.live || !key) return;
  const title = p?.t ?? player.card?.title ?? '';
  send(
    {
      channel: key,
      // From what is here of it, by the clock of the house. Without a guide there is no end to go by: two hours, or until it is stopped.
      start: 0,
      stop: p?.e ?? 0,
      title,
      fromReel: true,
      ...(key.startsWith('e:') ? { event: key } : {}),
      ...(series ? { series: true } : {}),
    },
    series
      ? `Every episode of ${title} will be recorded.`
      : `Recording ${title} ${p ? `until ${clockTime(p.e, h24())}` : 'until you stop it, or for two hours'}.`,
  );
}
/** Ends it now, which is the house's now, and says what there is of it. */
export function stopRecording(r: Recording): void {
  later.stopRecording(r.id).then(
    ({ secs }) => {
      invalidate('recordings', 'library');
      if (secs) notices.say(`Kept ${length(secs)} of ${r.card.title}. It's in your Library.`, { kind: 'good' });
      else notices.say(`Nothing had come in yet, so nothing of ${r.card.title} is kept.`);
    },
    (err: unknown) => notices.fail(err),
  );
}
/** What a running recording has so far. */
export const recorded = (r: Recording): string =>
  r.since ? `Since ${clockTime(r.since, h24())}` : 'Waiting for the picture';

export function recordMenu(now: Recording | undefined): MenuItems {
  const p = player.program;
  const live = player.live;
  if (!live) return [];
  const from = p && Math.max(p.s, live.windowStart);
  const late = p && p.s < live.windowStart - 60;
  return [
    now
      ? !session.kid && {
          label: `Stop recording ${now.card.title}`,
          icon: 'stop',
          note: now.since ? `${recorded(now)}. What is here is kept` : recorded(now),
          run: () => stopRecording(now),
        }
      : {
          label: p ? `Record ${p.t}` : 'Record from now',
          icon: 'record',
          note:
            p && from
              ? `${late ? 'From' : 'From its start,'} ${clockTime(from, h24())} until ${clockTime(p.e, h24())}`
              : 'For two hours, or until you stop it',
          run: () => program(false),
        },
    p && !player.session?.key.startsWith('e:')
      ? { label: 'Record every episode', icon: 'loop', run: () => program(true) }
      : undefined,
    {
      label: 'Keep a part of what was on',
      icon: 'reel',
      note: 'Choose where it starts and ends',
      run: () => (stage.panel = 'keep'),
    },
  ];
}
