import { SvelteMap } from 'svelte/reactivity';
import { play } from '../actions';
import {
  data,
  invalidate,
  marks,
  notices,
  offerClosed,
  session,
  type Action,
  type Card,
  type Recording,
  type Reminder,
} from '../api';
import { later, laterData } from '../api/later';
import { queue } from '../api/turns';
import type { Program } from '../api/model';
import type { GuideChannel } from '../api/types';
import { clock } from '../clock.svelte';
import { clockTime, dayName } from '../format/time';
import { player } from '../player';
import { recordingWords, recordKey, saveProgram, stateOfRecording, toldRecording, type RecordState } from '../record';
import type { IconName, MenuItems } from '../ui';
import { router } from '../../router';
import { cancelOf, canceledSaid, covers, otherSaid, partSaid, partState, type Stretch } from './covers';

/**
 * What can be done with a program: watch it, start it over, record it, be reminded of it. The same for a box in the grid, a line in a
 * schedule, the reader and the sheet.
 */
/** The little a program needs to know about its channel. */
export type On = Pick<GuideChannel, 'key' | 'name'> & Partial<Omit<GuideChannel, 'key' | 'name'>>;

export const reminderKey = (channel: string, start: number) => `${channel}@${start}`;

class Programs {
  /** Recordings asked for or canceled here, until the server has answered and its list has been read again. */
  #over = new SvelteMap<string, { on: boolean }>();
  /** Shows a press at once. What comes back ends it, unless a later press has taken its place. */
  #lay(key: string, on: boolean): () => void {
    const mine = { on };
    this.#over.set(key, mine);
    return () => void (this.#over.get(key) === mine && this.#over.delete(key));
  }
  /*
   * Worked out when an answer changes, by hand and not with $derived: a derived that belongs to no component does not wake the
   * answers it reads.
   */
  #lists: { recordings?: Recording[] | undefined; reminders?: Reminder[] | undefined } = {};
  #kept = new Map<string, Recording[]>();
  #said = new Set<string>();
  #byChannel(): Map<string, Recording[]> {
    const all = data.recordings().data;
    if (all === this.#lists.recordings) return this.#kept;
    this.#lists.recordings = all;
    this.#kept = new Map();
    for (const r of all ?? []) {
      if (r.state !== 'scheduled' && r.state !== 'recording' && r.state !== 'waiting') continue;
      const list = this.#kept.get(r.channel);
      if (list) list.push(r);
      else this.#kept.set(r.channel, [r]);
    }
    return this.#kept;
  }
  #told(): Set<string> {
    const all = laterData.reminders().data;
    if (all !== this.#lists.reminders) {
      this.#lists.reminders = all;
      this.#said = new Set(all?.map((r) => r.key));
    }
    return this.#said;
  }

  /** The recording that keeps all of this program, its own before another. */
  recordingOf(channel: string, p: Stretch): Recording | undefined {
    let all: Recording | undefined;
    for (const r of this.#byChannel().get(channel) ?? []) {
      const cover = covers(r, p);
      if (cover === 'own') return r;
      if (cover === 'all') all ??= r;
    }
    return all;
  }
  /** Those that keep only a part of it, such as a stretch booked by hand. */
  partsOf(channel: string, p: Stretch): Recording[] {
    return (
      this.#byChannel()
        .get(channel)
        ?.filter((r) => covers(r, p) === 'part') ?? []
    );
  }
  /** On their list, as the library or the program's sheet says it, or as it was just pressed. */
  saved(channel: string, s: number, sheet = false): boolean {
    const listed = sheet || data.library().data?.programs.some((p) => p.channel === channel && p.start === s);
    return marks.listed({ key: reminderKey(channel, s), listed: !!listed });
  }
  save(on: On, p: Program, yes: boolean): void {
    void saveProgram(on.key, p.s, p.t, yes);
  }
  /** All of it is to be recorded, or is being. */
  records(channel: string, p: Stretch): boolean {
    return this.#over.get(reminderKey(channel, p.s))?.on ?? this.recordingOf(channel, p) !== undefined;
  }
  /** What its mark shows and says. Just pressed, it is as asked until the server has said what it will do. */
  recordState(channel: string, p: Stretch): RecordState | undefined {
    if (this.records(channel, p)) {
      const r = this.recordingOf(channel, p);
      return r ? stateOfRecording(r) : 'scheduled';
    }
    const part = this.partsOf(channel, p)[0];
    return part && partState(part);
  }
  /** Its mark in words; while all of it is being recorded, until when. */
  recordWords(channel: string, p: Stretch): string {
    const words = recordingWords(this.recordState(channel, p));
    const until = this.recordingOf(channel, p)?.until;
    return until ? `${words} until ${clockTime(until, session.prefs.clock24)}` : words;
  }
  /** What is being recorded on a channel now and no line about a part says: by which booking, and until when. */
  runningSaid(channel: string, p: Stretch | undefined): string[] {
    const all = (this.#byChannel().get(channel) ?? [])
      .filter((r) => r.since && r.until && r.card.lock !== 'shut' && !(p && covers(r, p) === 'part'))
      .map(
        (r) =>
          `${p && covers(r, p) === 'own' ? 'Recording' : `“${r.card.title}” is recording`} until ${clockTime(r.until!, session.prefs.clock24)}.`,
      );
    return [...new Set(all)]; // two bookings of one name and end are one sentence
  }
  /** Which part of it is booked, and by which booking; nothing where all of it is. */
  partsSaid(channel: string, p: Stretch): string[] {
    if (this.records(channel, p)) return [];
    return [...new Set(this.partsOf(channel, p).map((r) => partSaid(r, p, session.prefs.clock24)))];
  }
  /** Which booking records it, where that is another one than its own: by which hours. */
  otherSaid(channel: string, p: Stretch): string | undefined {
    const r = this.recordingOf(channel, p);
    return r && otherSaid(r, p, session.prefs.clock24);
  }
  reminded(channel: string, s: number): boolean {
    const key = reminderKey(channel, s);
    return marks.reminded(key, this.#told().has(key));
  }
  /** Every mark there is, in a word: read it to be drawn again when that changes, and not when an answer brought the same ones. */
  get marks(): string {
    const kept = [...this.#byChannel().values()]
      .flat()
      .map((r) => `${r.channel}@${r.start}-${r.stop} ${stateOfRecording(r)}`);
    return [...kept, '', ...this.#told(), '', ...[...this.#over].map(([k, o]) => `${k} ${o.on}`)].join();
  }

  /** Every episode: the form opens with what the guide says, for the nights and the rest. */
  series(on: On, p: Program): void {
    void import('../../series/open').then((m) =>
      m.openSeries({ title: p.t, start: p.s, channel: { ...on, title: on.name } }),
    );
  }
  /** False when the server did not take it, which has been said: a form that asked stays open with what was typed. */
  async record(on: On, p: Program): Promise<boolean> {
    const key = reminderKey(on.key, p.s);
    const giveWay = this.#lay(key, true);
    const turn = queue(recordKey(on.key, p.s), async () => {
      const r = await later.record({
        channel: on.key,
        start: p.s,
        stop: p.e,
        title: p.t,
        fromReel: p.s < clock.now(),
      });
      // Before its turn ends: a cancel that waits behind it looks for it here.
      data.recordings().patch((all) => [r, ...all.filter((x) => x.id !== r.id)]);
      return r;
    });
    try {
      const r = await turn.done;
      invalidate('library', 'program');
      void invalidate('recordings').then(giveWay);
      // Canceled again while it was on its way: what is shown and said is that press's.
      if (!turn.latest()) return true;
      toldRecording(r, () => void this.unrecord(on, p, r, true), recordKey(on.key, p.s));
      // A channel without catch-up: when the TV is streaming at that hour, somebody has to say what goes first. Asked of what is
      // known here and not of the server's sentence, which may be worded anew.
      if (!session.kid && r.state === 'scheduled' && !r.warn && !r.must && !on.catchup)
        offerClosed('If another TV app is streaming then, you are asked here while Tallylamp is open.');
      return true;
    } catch (err) {
      giveWay();
      notices.fail(err);
      return false;
    }
  }

  /**
   * `made`: what the button that was pressed spoke of, so that a press on an old sheet or menu takes nothing that was
   * booked since, and nothing that was changed since either. `undo`: the Undo of the press that made it, which says
   * nothing more.
   */
  async unrecord(on: On, p: Program, made?: Recording, undo = false): Promise<void> {
    // It is shown as not recorded only where nothing else keeps all of it.
    const stays =
      made &&
      (covers(made, p) === 'part' ||
        this.#byChannel()
          .get(on.key)
          ?.some((x) => x.id !== made.id && ['own', 'all'].includes(covers(x, p) ?? '')));
    const giveWay = stays ? () => undefined : this.#lay(reminderKey(on.key, p.s), false);
    let r = made;
    let other: string | undefined;
    // Looked for in its turn: the press that asks for it may still be on its way.
    const turn = queue(recordKey(on.key, p.s), async () => {
      r ??= this.recordingOf(on.key, p);
      if (!r) return;
      const { id } = r;
      // By what it is now: once it has gone it is in no list.
      other = canceledSaid(r, p, session.prefs.clock24);
      // Only as the button knew it: a menu that stayed open may offer to delete what has been stopped and kept meanwhile.
      // One drawn before the list was read knows none, and goes by what is here now.
      await later.removeRecording(id, r.stamp);
      data.recordings().patch((all) => all.filter((x) => x.id !== id));
    });
    try {
      await turn.done;
      invalidate('series', 'library', 'program');
      void invalidate('recordings').then(giveWay);
      if (!turn.latest()) return;
      if (r && !undo) notices.say(other ?? `Canceled the recording of ${p.t}.`, { about: [recordKey(on.key, p.s)] });
    } catch (err) {
      giveWay();
      notices.fail(err);
      void invalidate('recordings'); // one that was kept: the next press speaks of it as it is
    }
  }
  remind(on: On, p: Program, yes: boolean): void {
    marks.setReminder(
      reminderKey(on.key, p.s),
      yes ? { channel: on.key, start: p.s, title: p.t, before: 5 } : null,
      p.t,
    );
  }
}
// Made here and not where it is first used: what a page makes stops following when that page is gone.
const all = new Programs();
export const programs = (): Programs => all;

// ---- playing ----

export function cardOf(on: On, p?: Program, next?: Program): Card {
  return {
    key: on.key,
    kind: 'channel',
    title: on.name,
    play: { key: on.key },
    ...(on.logo ? { logo: on.logo, plate: on.plate } : {}),
    ...(on.hue ? { hue: on.hue } : {}),
    ...(on.number ? { number: on.number } : {}),
    ...(on.fav ? { fav: true } : {}),
    ...(p ? { on: { title: p.t, start: p.s, stop: p.e, ...(next ? { next: next.t } : {}) } } : {}),
  };
}
export function watch(on: On, p?: Program): void {
  // It is on already, small or beside the guide: bring it up instead of starting it again.
  if (player.target?.key === on.key && player.on && player.isLive && !player.failure) {
    router.go(router.href('watch', { key: on.key }));
    return;
  }
  play({ key: on.key }, cardOf(on, p));
}
export function replay(on: On, p: Program): void {
  play({ key: on.key, start: p.s, stop: p.e }, cardOf(on, p));
}

// ---- what can be done ----

export type Phase = 'past' | 'on' | 'ahead';
export const phaseOf = (p: { s: number; e: number }, now: number): Phase =>
  p.e <= now ? 'past' : p.s <= now ? 'on' : 'ahead';
/** The provider still has it. */
export const canReplay = (on: On, p: { s: number }, now: number): boolean =>
  !!on.catchup && p.s > now - on.catchup * 86_400;

export interface Act {
  id: string;
  label: string;
  icon: IconName;
  note?: string | undefined;
  /** What Enter does. */
  first?: boolean;
  /** Something that is on: drawn as pressed. */
  on?: boolean;
  hint?: string;
  run: () => void;
}
const ICON: Record<string, IconName> = {
  watch: 'play',
  'start-over': 'restart',
  catchup: 'play',
  record: 'record',
  'record-series': 'loop',
  remind: 'bell',
};

/**
 * What can be done with a program, best first. `given` is the server's list when it is here; until then the same is worked out from
 * what we know, so the buttons do not jump when it arrives.
 */
export function actsOf(
  on: On,
  p: Program,
  now: number,
  given?: readonly Action[],
  about?: { saved?: boolean; savable?: boolean },
): Act[] {
  const mine = programs();
  const phase = phaseOf(p, now);
  const records = mine.records(on.key, p);
  const told = mine.reminded(on.key, p.s);
  const can = session.features;
  const words = new Map(given?.map((a) => [a.id, a]));
  const out: Act[] = [];
  const add = (id: string, label: string, run: () => void, more: Partial<Act> = {}) =>
    out.push({ id, label, icon: ICON[id] ?? 'info', note: words.get(id)?.note, run, ...more });

  if (phase === 'on') add('watch', 'Watch', () => watch(on, p), { first: true });
  if (phase !== 'ahead' && can?.catchup !== false && canReplay(on, p, now)) {
    const back = () => replay(on, p);
    if (phase === 'on') add('start-over', 'Start over', back);
    else add('catchup', 'Watch', back, { first: true });
  }
  if (phase !== 'past' && can?.recording !== false) {
    const h24 = session.prefs.clock24;
    if (!records)
      add('record', 'Record', () => void mine.record(on, p), {
        hint: 'r',
        ...(phase === 'ahead' ? { first: true } : {}),
      });
    else if (!session.kid) {
      // The press takes it away, so the button says that; that it is recorded is said beside it, by the lamp or a line.
      const made = mine.recordingOf(on.key, p);
      const c = made && cancelOf(made, p, h24);
      add('record', c?.label ?? 'Cancel recording', () => void mine.unrecord(on, p, made), {
        on: true,
        hint: 'r',
        note: c?.note,
      });
    }
    // Beside "Record": what keeps only a part of it goes by its own name.
    if (!records && !session.kid)
      for (const part of mine.partsOf(on.key, p)) {
        const c = cancelOf(part, p, h24);
        add(`record:${part.id}`, c.label, () => void mine.unrecord(on, p, part), { icon: 'close', note: c.note });
      }
    if (!records) add('record-series', 'Record series', () => mine.series(on, p));
  }
  if (phase === 'ahead')
    add('remind', told ? 'Cancel reminder' : 'Remind me', () => mine.remind(on, p, !told), {
      on: told,
      ...(told ? { icon: 'bellOn' } : {}),
    });
  // For later: what is still to come, on, or still to be had. The server knows best, its sheet says so.
  const kept = mine.saved(on.key, p.s, about?.saved);
  if (kept || (about ? about.savable : phase !== 'past' || canReplay(on, p, now)))
    add('save', kept ? 'Remove from watchlist' : 'Add to watchlist', () => void mine.save(on, p, !kept), {
      icon: kept ? 'check' : 'plus',
      on: kept,
    });
  // Something the server offers that this version has no words for.
  for (const a of given ?? [])
    if (a.target && !out.some((x) => x.id === a.id) && !/^cancel-/.test(a.id))
      add(a.id, a.label, () => play(a.target!, cardOf(on, p)));
  return out;
}

export function menuOf(on: On, p: Program | undefined, now: number, more: MenuItems = []): MenuItems {
  return [
    ...(p
      ? actsOf(on, p, now).map((a) => ({
          label: a.id === 'watch' ? `Watch ${on.name}` : a.label,
          icon: a.icon,
          run: a.run,
          ...(a.hint ? { hint: a.hint } : {}),
          ...(a.note ? { note: a.note } : {}),
        }))
      : [{ label: `Watch ${on.name}`, icon: 'play' as const, run: () => watch(on) }]),
    ...more,
  ];
}

/** "8:00 to 9:00 PM", with the day in front when it is not today. */
export function whenOf(p: { s: number; e: number }, now: number, h24: boolean): string {
  const day = dayName(p.s, now);
  const a = clockTime(p.s, h24);
  const b = clockTime(p.e, h24);
  const range = !h24 && a.slice(-2) === b.slice(-2) ? `${a.slice(0, -3)} to ${b}` : `${a} to ${b}`;
  return day === 'Today' ? range : `${day}, ${range}`;
}
/** The words beside a title: "New", "Live". */
export function flagOf(p: Program): string {
  const f = p.f ?? 0;
  return f & 2 ? 'Live' : f & 16 ? 'Premiere' : f & 1 ? 'New' : f & 4 ? 'Repeat' : '';
}
