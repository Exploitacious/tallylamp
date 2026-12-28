import { SvelteMap } from 'svelte/reactivity';
import { play } from '../actions';
import { data, invalidate, marks, notices, session, type Card, type EventCard, type Recording } from '../api';
import { setFollow } from '../api/acts';
import { later, laterData } from '../api/later';
import { queue } from '../api/turns';
import { clock } from '../clock.svelte';
import { player } from '../player';
import { begun, gameKey, stateOfRecording, toldRecording, type RecordState } from '../record';
import type { MenuItems } from '../ui';
import { isLive, leagueOf } from './board';

/** What can be done with a game: watch a feed, be reminded, record it, follow a side. */
class Games {
  /** Asked for here, until the server has answered and what it says has been read again. */
  #over = new SvelteMap<string, { on: boolean }>();
  /** The one a press here made, by game: of one with no time of its own, nothing else says it is its recording. */
  #made = new SvelteMap<string, number>();

  follows = (e: EventCard): boolean => {
    const sides = [e.home?.key, e.away?.key].filter((k): k is string => !!k);
    // The server says that one of them is followed, not which: what was changed here since counts more.
    const said = sides.map((k) => marks.followed(k, false));
    return said.some(Boolean) || (!!e.follow && !sides.some((k) => marks.unfollowed(k)));
  };
  follow(team: string, on: boolean, name: string): void {
    setFollow(team, on, name);
  }
  /** Which sides are followed, from the person's own list. */
  followed = (team: string | undefined): boolean =>
    !!team && marks.followed(team, !!data.library().data?.teams.some((t) => t.key === team));

  records = (e: EventCard): boolean => this.#over.get(e.key)?.on ?? (!!e.record || !!this.recordingOf(e));
  recordingOf(e: EventCard): Recording | undefined {
    const feeds = new Set(e.feeds.map((f) => f.channel));
    const made = this.#made.get(e.key);
    const open = data
      .recordings()
      .data?.filter((r) => r.state === 'scheduled' || r.state === 'recording' || r.state === 'waiting');
    return (
      open?.find((r) => r.id === made) ??
      open?.find((r) => (r.card.title === e.title || feeds.has(r.channel)) && Math.abs(r.start - e.begins) < 3600)
    );
  }
  /** Something of it is kept: from the list of recordings, else as the games came with it. */
  begun = (e: EventCard): boolean => {
    const r = this.recordingOf(e);
    return r ? begun(r) : e.recordState === 'recording';
  };
  /** What its mark shows and says: from the list of recordings, else as the games came with it. */
  recordState(e: EventCard): RecordState | undefined {
    const asked = this.#over.get(e.key)?.on;
    if (asked === false) return undefined;
    const r = this.recordingOf(e);
    if (r) return stateOfRecording(r);
    // Just pressed, it is as asked until the server has said what it will do.
    return (e.recordState as RecordState | undefined) ?? (asked ? 'scheduled' : undefined);
  }
  async record(e: EventCard, on: boolean): Promise<void> {
    const mine = { on };
    this.#over.set(e.key, mine);
    // Not over a later press.
    const giveWay = () => void (this.#over.get(e.key) === mine && this.#over.delete(e.key));
    // What is known of the recordings is changed before its turn ends: the press that waits behind it looks there.
    const turn = queue(gameKey(e.key), async () => {
      if (!on) {
        const r = this.recordingOf(e);
        if (!r) return;
        await later.removeRecording(r.id);
        data.recordings().patch((all) => all.filter((x) => x.id !== r.id));
        return;
      }
      const start = e.begins || clock.now();
      const r = await later.record({
        channel: e.feeds[0]?.channel ?? e.key,
        start,
        stop: e.ends || start + 3 * 3600,
        title: e.title,
        padStart: 2,
        padStop: 30, // games run over
        fromReel: start < clock.now(),
        event: e.key,
      });
      this.#made.set(e.key, r.id);
      data.recordings().patch((all) => [r, ...all.filter((x) => x.id !== r.id)]);
      return r;
    });
    try {
      const r = await turn.done;
      invalidate('library');
      // Once read again the server says it, also what another device books or cancels from now on.
      void invalidate('recordings', 'events').then(giveWay);
      if (r && turn.latest()) toldRecording(r, () => void this.record(e, false), gameKey(e.key));
    } catch (err) {
      giveWay();
      notices.fail(err);
    }
  }
  reminded = (e: EventCard): boolean =>
    marks.reminded(e.key, !!e.reminder || !!laterData.reminders().data?.some((r) => r.key === e.key));
  remind(e: EventCard, on: boolean): void {
    marks.setReminder(e.key, on ? { channel: e.key, start: e.begins, title: e.title, before: 5 } : null, e.title);
  }
}
export const games = new Games();

export const cardOfGame = (e: EventCard): Card => ({
  key: e.key,
  kind: 'event',
  title: e.title,
  sub: leagueOf(e),
  hue: e.hue,
  play: { key: e.key },
  ...(e.begins ? { starts: e.begins } : {}),
  ...(isLive(e, clock.now()) ? { on: { title: e.title, start: e.begins, stop: e.ends } } : {}),
});

/** Plays a game, or one of its feeds. Up and down then go through the other games that are on. */
export function playGame(e: EventCard, among: readonly EventCard[], source?: string): void {
  const now = clock.now();
  const on = among.filter((x) => isLive(x, now) || x.key === e.key);
  player.lineup = on.length > 1 ? on.map(cardOfGame) : [];
  play({ key: e.key, ...(source ? { source } : {}) }, cardOfGame(e));
}

export function gameMenu(e: EventCard, among: readonly EventCard[], about: () => void): MenuItems {
  const now = clock.now();
  const live = isLive(e, now);
  const records = games.records(e);
  const told = games.reminded(e);
  const sides = [e.away, e.home].filter((s) => !!s?.key);
  return [
    live && { label: 'Watch', icon: 'play', run: () => playGame(e, among) },
    !live &&
      e.begins > now && {
        label: told ? 'Cancel reminder' : 'Remind me',
        icon: told ? 'bellOn' : 'bell',
        run: () => games.remind(e, !told),
      },
    session.features?.recording !== false &&
      !(records && session.kid) && {
        label: records ? (games.begun(e) ? 'Stop and delete recording' : 'Cancel recording') : 'Record',
        icon: 'record',
        run: () => void games.record(e, !records),
      },
    !live && {
      label: 'Try channel',
      icon: 'tv',
      note: 'May show nothing until it starts',
      run: () => playGame(e, among),
    },
    { label: 'Event details', icon: 'info', run: about },
    e.feeds.length > 1 ? null : undefined,
    ...(e.feeds.length > 1
      ? e.feeds.map((f) => ({
          label: `Watch ${f.label}`,
          icon: 'channels' as const,
          run: () => playGame(e, among, f.source),
        }))
      : []),
    sides.length ? null : undefined,
    ...sides.map((s) => {
      const on = games.followed(s!.key);
      return {
        label: on ? `Stop following ${s!.name}` : `Follow ${s!.name}`,
        icon: on ? ('starOn' as const) : ('star' as const),
        run: () => games.follow(s!.key!, !on, s!.name),
      };
    }),
  ];
}
