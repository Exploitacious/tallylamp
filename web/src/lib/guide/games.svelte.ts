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
import { cancelOf, canceledSaid, covers, partSaid, partState, sameName, type Cover } from './covers';

/** What can be done with a game: watch a feed, be reminded, record it, follow a side. */
class Games {
  /** Asked for here, until the server has answered and what it says has been read again. */
  #over = new SvelteMap<string, { on: boolean }>();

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
  /**
   * What is to be recorded of this game, with how much of it each keeps (guide/covers.ts). What was asked for another game
   * is not this one's, and what somebody made of the channel counts by the hours it keeps.
   */
  #booked(e: EventCard): { r: Recording; cover: Cover }[] {
    const feeds = new Set(e.feeds.map((f) => f.channel));
    const span = spanOf(e);
    return (data.recordings().data ?? []).flatMap((r) => {
      if (r.state !== 'scheduled' && r.state !== 'recording' && r.state !== 'waiting') return [];
      // Without a time only the game itself says which is its own.
      const may =
        r.event === e.key || (!r.event && !!e.begins && (sameName(r.card.title, e.title) || feeds.has(r.channel)));
      const cover = may ? covers(r, span) : undefined;
      return cover ? [{ r, cover }] : [];
    });
  }
  /** The recording that keeps all of the game, its own before another. */
  recordingOf(e: EventCard): Recording | undefined {
    const all = this.#booked(e);
    return (all.find((x) => x.cover === 'own') ?? all.find((x) => x.cover === 'all'))?.r;
  }
  /** Those that keep only a part of it. */
  partsOf(e: EventCard): Recording[] {
    return this.#booked(e).flatMap((x) => (x.cover === 'part' ? [x.r] : []));
  }
  /** Which part of it is booked, and by which booking; nothing where all of it is. */
  partsSaid(e: EventCard): string[] {
    if (this.records(e)) return [];
    return [...new Set(this.partsOf(e).map((r) => partSaid(r, spanOf(e), session.prefs.clock24)))];
  }
  /** Something of it is kept: from the list of recordings, else as the games came with it. */
  begun = (e: EventCard): boolean => {
    const r = this.recordingOf(e);
    return r ? begun(r) : e.recordState === 'recording';
  };
  /** What its mark shows and says: from the list of recordings, else as the games came with it. */
  recordState(e: EventCard): RecordState | undefined {
    if (this.records(e)) {
      const r = this.recordingOf(e);
      // Just pressed, it is as asked until the server has said what it will do.
      return r ? stateOfRecording(r) : ((e.recordState as RecordState | undefined) ?? 'scheduled');
    }
    const part = this.partsOf(e)[0];
    return part && partState(part);
  }
  /**
   * `made`: what the button that was pressed spoke of, so that a press on an old sheet or menu takes nothing that was
   * booked since, and nothing that was changed since either. `undo`: the Undo of the press that made it, which says
   * nothing more.
   */
  async record(e: EventCard, on: boolean, made?: Recording, undo = false): Promise<void> {
    const mine = { on };
    // Taken away, it is shown as not recorded only where nothing else keeps all of it.
    const stays =
      !on && made && this.#booked(e).some((x) => (x.r.id === made.id ? x.cover === 'part' : x.cover !== 'part'));
    if (!stays) this.#over.set(e.key, mine);
    // Not over a later press.
    const giveWay = () => void (this.#over.get(e.key) === mine && this.#over.delete(e.key));
    let gone: string | undefined;
    // What is known of the recordings is changed before its turn ends: the press that waits behind it looks there.
    const turn = queue(gameKey(e.key), async () => {
      if (!on) {
        const r = made ?? this.recordingOf(e);
        if (!r) return;
        const said = canceledSaid(r, spanOf(e), session.prefs.clock24);
        // Only as the button knew it: a menu that stayed open may offer to delete what has been stopped and kept meanwhile.
        // One drawn before the list was read knows none, and goes by what is here now.
        await later.removeRecording(r.id, r.stamp);
        data.recordings().patch((all) => all.filter((x) => x.id !== r.id));
        gone = said;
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
      data.recordings().patch((all) => [r, ...all.filter((x) => x.id !== r.id)]);
      return r;
    });
    try {
      const r = await turn.done;
      invalidate('library');
      // Once read again the server says it, also what another device books or cancels from now on.
      void invalidate('recordings', 'events').then(giveWay);
      if (!turn.latest()) return;
      if (r) toldRecording(r, () => void this.record(e, false, r, true), gameKey(e.key));
      // Another one than the game's own went: it is named.
      else if (gone && !undo) notices.say(gone, { about: [gameKey(e.key)] });
    } catch (err) {
      giveWay();
      notices.fail(err);
      void invalidate('recordings'); // one that was kept: the next press speaks of it as it is
    }
  }
  reminded = (e: EventCard): boolean =>
    marks.reminded(e.key, !!e.reminder || !!laterData.reminders().data?.some((r) => r.key === e.key));
  remind(e: EventCard, on: boolean): void {
    marks.setReminder(e.key, on ? { channel: e.key, start: e.begins, title: e.title, before: 5 } : null, e.title);
  }
}
export const games = new Games();

/** A game as a stretch of time; one that says no end runs three hours. */
export const spanOf = (e: EventCard) => ({ s: e.begins, e: e.ends || e.begins + 3 * 3600, t: e.title, event: e.key });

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
  // Bound now: what is pressed later takes away what this menu spoke of, or nothing.
  const made = games.recordingOf(e);
  const named = made && cancelOf(made, spanOf(e), session.prefs.clock24);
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
        label: records
          ? (named?.label ?? (games.begun(e) ? 'Stop and delete recording' : 'Cancel recording'))
          : 'Record',
        icon: 'record',
        ...(records && named?.note ? { note: named.note } : {}),
        run: () => void games.record(e, !records, made),
      },
    ...(records || session.kid
      ? []
      : games.partsOf(e).map((part) => {
          const c = cancelOf(part, spanOf(e), session.prefs.clock24);
          const run = () => void games.record(e, false, part);
          return { label: c.label, icon: 'close' as const, ...(c.note ? { note: c.note } : {}), run };
        })),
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
