import { holds, read } from '../holds.svelte';
import { invalidate } from './cache.svelte';
import { api, ApiError, page } from './client';
import { events } from './events.svelte';
import { marks, notices, session, STALE, type Mark, type Said, type Under } from './stores.svelte';
import './tabs'; // what is written through here, the other tabs hear
import type * as T from './types';

/**
 * Writes about the same thing go out one after another, never side by side: sent together, the older of two can arrive last and
 * win. What a write is about is a name with slashes, and a name meets everything under it: `seen/<show>` and
 * `seen/<show>/2/4`, `history` and `history/3`. Writes about different things do not wait for each other. A page that is left
 * sends what still waits at once.
 */
interface Write {
  about: string[];
  /** What it sets, where that is all it does: one that has not left yet is then not sent once another sets it anew. */
  value: unknown;
  /** Setting it also replaces what is under it: a whole show's "watched" and its episodes'. */
  wide: boolean;
  going: boolean;
  overtaken: boolean;
  done: Promise<unknown>;
  go: () => void;
  /** It is never sent. */
  skip: () => void;
}
/** Not answered yet, oldest first. */
const line: Write[] = [];
/** The latest writes of this tab, by what they are about and the name each went out under. */
export const sent: { about: string[]; press: string }[] = [];
/** What the server just took, while more about it waits: it is not told the same again, and the press gets the same answer. */
const took = new Map<string, { value: unknown; answer: unknown }>();

const under = (name: string, above: string) => name.startsWith(`${above}/`);
const meets = (a: string[], b: string[]) => a.some((x) => b.some((y) => x === y || under(x, y) || under(y, x)));
/** `a` leaves nothing of what `b` set. */
const covers = (a: Write, b: Write) => b.about.every((y) => a.about.some((x) => x === y || (a.wide && under(y, x))));

function pump(): void {
  for (const w of [...line])
    if (!w.going && (page.leaving || !line.slice(0, line.indexOf(w)).some((x) => meets(x.about, w.about)))) w.go();
}
function out(w: Write): void {
  const i = line.indexOf(w);
  if (i >= 0) line.splice(i, 1);
  // Kept only as long as something waits on the same: after that the server is told again, whatever another device did meanwhile.
  for (const k of [...took.keys()]) if (!line.some((x) => meets([k], x.about))) took.delete(k);
}

export interface Turn<R> {
  done: Promise<R>;
  /** It was overtaken before it left, and was never sent: the newer one speaks. */
  skipped: () => boolean;
  /** Nothing newer has been said about the same. */
  latest: () => boolean;
}

export function queue<R>(
  about: string | string[],
  send: (press: string) => Promise<R>,
  {
    value,
    wide = false,
    speaks,
    reads = false,
  }: {
    value?: unknown;
    wide?: boolean;
    speaks?: string[] | undefined;
    /** It only asks: what was pressed before it still speaks, and so does what was said of that. */
    reads?: boolean;
  } = {},
): Turn<R> {
  // It waits its turn as this person's: the server would give it to whoever is here by then.
  const who = session.profile?.id;
  // The name it goes out under, for a deletion that is pressed after it (followed).
  const press = Math.random().toString(36).slice(2, 10);
  let skipped = false;
  let yes!: (answer: R) => void;
  let no!: (err: unknown) => void;
  const done = new Promise<R>((resolve, reject) => {
    yes = resolve;
    no = reject;
  });
  const w: Write = {
    about: [about].flat(),
    value,
    wide,
    going: false,
    overtaken: false,
    done,
    skip() {
      skipped = true;
      out(w);
      yes(undefined as R);
    },
    go() {
      w.going = true;
      const one = value !== undefined && w.about.length === 1 ? w.about[0] : undefined;
      const had = one === undefined ? undefined : took.get(one);
      const answered = (answer: R) => {
        if (one !== undefined) took.set(one, { value, answer });
        out(w);
        yes(answer);
        pump();
      };
      const refused = (err: unknown) => {
        out(w);
        no(err);
        pump();
      };
      if (session.profile?.id !== who)
        return refused(new ApiError(0, 'profile', "Your change wasn't saved, because the profile changed."));
      if (had && had.value === value) return answered(had.answer as R);
      for (const k of [...took.keys()]) if (meets([k], w.about)) took.delete(k);
      // Called here and now: a page that is being left has no later.
      new Promise<R>((resolve) => resolve(send(press))).then(answered, refused);
    },
  };
  // A new press on a thing: what was said of the one before goes. A write about a whole kind, such as `history`, is no
  // press on any one of it; one about a channel list says which of its channels were pressed (later.ts).
  if (!reads) notices.withdraw(speaks ?? w.about.filter((a) => a.includes('/')));
  for (const x of [...line]) {
    if (reads || !covers(w, x)) continue;
    x.overtaken = true;
    if (!x.going && value !== undefined && x.value !== undefined) x.skip();
  }
  if (!reads && sent.push({ about: w.about, press }) > 64) sent.shift();
  line.push(w);
  pump();
  return { done, skipped: () => skipped, latest: () => !w.overtaken };
}

/** A write that only has to keep its turn. */
export const inTurn = <R>(about: string | string[], send: (press: string) => Promise<R>): Promise<R> =>
  queue(about, send).done;

/** What changes many things at once goes by a name of its own: a deletion of one of them follows that too. */
const MANY: Record<string, string> = { recording: 'series', list: 'channel', group: 'channel' };
/**
 * The writes this tab has sent, or is about to, that can have changed these things (`Removal.id`), by their names. A
 * deletion says that it was pressed after them, and the server does not hold against it what they made of the thing
 * (internal/model/stamp.go): one's own change never stands in the way, answered or not, also from a page that is left.
 */
export function followed(things: string): string[] {
  const about = things.split(' ').flatMap((t) => [t, MANY[t.split('/')[0]!] ?? t]);
  return sent.filter((w) => meets(w.about, about)).map((w) => w.press);
}

/** Every write is answered: asked for before somebody else is put on this device. */
export async function written(): Promise<void> {
  while (line.length) await Promise.allSettled(line.map((w) => w.done));
}

// Before the others that hear of it: what they send then must not wait either.
addEventListener(
  'pagehide',
  () => {
    page.leaving = true;
    pump();
  },
  { capture: true },
);
addEventListener('pageshow', () => (page.leaving = false));

// ---- marks ----

/** What is shown: what the server has, and the presses still on their way laid over it, oldest first. */
function redraw(over: Said, { had, on }: Under): void {
  const want = new Map(had);
  for (const change of on) change(want);
  for (const k of [...over.keys()]) if (!want.has(k)) over.delete(k);
  for (const [k, v] of want) over.set(k, v);
}

/** The rest of `marks.set`, which has shown the change already. */
export async function press(
  state: Under,
  change: Under['on'][number],
  send: () => Promise<unknown>,
  about: string[],
  on: boolean | string,
  stale: string[],
  got?: (answer: unknown) => void,
): Promise<boolean | undefined> {
  const value = about.length === 1 ? on : undefined;
  const turn = queue(about, send, { value, wide: about[0]?.startsWith('seen/') });
  let answer: unknown;
  let refusal: { err: unknown } | undefined;
  try {
    answer = await turn.done;
  } catch (err) {
    refusal = { err };
  }
  // Otherwise another person is here by now, and what is shown is not this one's any more.
  const here = marks.under === state;
  if (here) {
    state.on.splice(state.on.indexOf(change), 1);
    if (!refusal && !turn.skipped()) change(state.had);
    redraw(marks.over, state);
    if (!state.on.length) marks.under = undefined;
  }
  if (turn.skipped()) return undefined;
  if (refusal) {
    notices.fail(refusal.err);
    return false;
  }
  invalidate(...stale);
  got?.(answer);
  return (here && turn.latest()) || undefined;
}

/** Changes what the server is known to have of what was said here. What is still on its way stays over it. */
function correct(change: Under['on'][number]): void {
  if (marks.under) {
    change(marks.under.had);
    redraw(marks.over, marks.under);
  } else change(marks.over);
}

// ---- what the server says since ----

const MARKS: Record<string, Mark> = {
  favorites: 'fav',
  watchlist: 'listed',
  progress: 'seen',
  seen: 'seen',
  follows: 'followed',
  reminders: 'reminded',
  hidden: 'hidden',
  taste: 'taste',
};

/**
 * Of a star, the watchlist and a followed team a card may be held that is not read again: the player's, a row of the list
 * over the picture, an answer to a search. Left to such a card, it would show as before the press. So these do not give way
 * to the card but to what the server says now, asked for in their turn: after the presses before this.
 */
const HELD = /^(fav|listed|followed)\//;

async function readAnew(keys: string[]): Promise<void> {
  const who = session.profile?.id;
  let now: T.Library;
  try {
    now = await queue(keys, () => api.library(), { reads: true }).done;
  } catch (err) {
    console.warn('what the server has could not be read', err); // it stays as pressed until the server's next word
    return;
  }
  if (session.profile?.id !== who) return;
  const has: Record<string, { key: string }[]> = {
    fav: now.favorites,
    listed: [...now.watchlist, ...now.programs],
    followed: now.teams,
  };
  const otherwise: string[] = [];
  correct((m) => {
    for (const k of keys) {
      const at = k.indexOf('/');
      const thing = k.slice(at + 1);
      const there = has[k.slice(0, at)]!.some((c) => c.key === thing);
      if (m.has(k) && m.get(k) !== there) otherwise.push(k);
      m.set(k, there);
    }
  });
  // What was said of these is not so any more: the sentence goes, and its Undo.
  notices.withdraw(otherwise);
}

/**
 * Someone changed this on another screen: believe the server again. `all`: nobody can say what changed meanwhile. A press
 * that is still on its way stays on screen until it is answered. Here and not with the marks: nothing is marked or taken
 * away before this has loaded, and the first screen does not carry it.
 */
export function forget(what: string, key?: string): void {
  const mark = MARKS[what];
  const gone = `${what}/${key}`;
  if ((what === 'progress' || what === 'taste') && key && !marks.unsent.has(gone)) marks.taken.delete(gone);
  const all = what === 'all';
  if (all) for (const k of marks.taken.keys()) if (!marks.unsent.has(k)) marks.taken.delete(k);
  if (!mark && !all) return;
  // The thing, what is in it and what it is in: what was said of a show speaks of its episodes too.
  const of = all ? '' : key ? `${mark}/${key}/` : `${mark}/`;
  const touched = [...new Set([...marks.over.keys(), ...(marks.under?.had.keys() ?? [])])].filter(
    (k) => `${k}/`.startsWith(of) || of.startsWith(`${k}/`),
  );
  const held = touched.filter((k) => HELD.test(k));
  // Never pressed here, a card that is held shows it as it was all the same.
  const named = `${mark}/${key}`;
  if (key && HELD.test(named) && !held.includes(named)) held.push(named);
  correct((m) => touched.forEach((k) => HELD.test(k) || m.delete(k)));
  if (held.length) void readAnew(held);
}
/**
 * Another screen changed it, or nobody can say what was changed: what was said of it here goes, with its Undo. Of a star,
 * the watchlist and a team that is known once the server has been asked (`readAnew`). What this screen pressed it is not told.
 */
function elsewhere(what: string, key?: string): void {
  const mark = MARKS[what];
  const said = [...marks.over.keys(), ...(marks.under?.had.keys() ?? [])].filter(
    (k) => !HELD.test(k) && (what === 'all' || (mark && meets([k], [key ? `${mark}/${key}` : mark]))),
  );
  if (what === 'lists' || what === 'all') said.push(key ? `list/${key}` : 'list');
  // A change to many channels may have hidden them, or put them on a list: its Undo goes too (channels/edit.ts).
  if (['hidden', 'favorites', 'lists', 'all'].includes(what)) said.push('channels');
  notices.withdraw(said);
  forget(what, key);
}
events.on('back', () => elsewhere('all'));
events.on('changed', (c) => elsewhere(c.what, c.key));

/**
 * Gives back what one press wrote over, in its turn, in one step and as the server had it. `back`: what is known to stand again
 * (a star, a team followed); of anything else what was said here is forgotten and the next answer is believed. False when the
 * server did not do it, which has then been said.
 */
export async function takeBack(
  id: string,
  keys: { mark: Mark; key: string; back?: boolean }[],
  stale: string[],
): Promise<boolean> {
  const about = keys.map(({ mark, key }) => `${mark}/${key}`);
  try {
    await inTurn(about, () => api.undo(id));
  } catch (err) {
    notices.fail(err);
    return false;
  }
  correct((m) => {
    for (const { mark, key, back } of keys) {
      const k = `${mark}/${key}`;
      for (const u of [...m.keys()]) if (under(u, k)) m.delete(u);
      if (back === undefined) m.delete(k);
      else m.set(k, back);
    }
  });
  invalidate(...stale);
  return true;
}

/** A sentence, with Undo only for what a press did. `about`: the things it speaks of, by the names writes go by. */
export function tell(say: string, back: (() => void) | undefined, about: string[], kind?: 'good'): number {
  return notices.say(say, { about, kind: kind ?? 'info', action: back && { label: 'Undo', run: back } });
}

/**
 * What a mark says once the server has it. `press` names what to take back, and is empty when the press changed nothing:
 * then there is no Undo, which could only take away what an earlier press or another device put there. `back`: what stands
 * again once it is taken back.
 */
export function said(say: string, mark: Mark, key: string, back: boolean, press: string, stale: string[]): void {
  const undo = () => void takeBack(press, [{ mark, key, back }], stale);
  tell(say, press ? undo : undefined, [`${mark}/${key}`], back ? undefined : 'good');
}

/**
 * Takes a star or a watchlist entry away. The id takes it back to the place it had; none when the server did not do it, or
 * when something else was pressed since.
 */
export async function unmark(mark: 'fav' | 'listed', key: string): Promise<string | undefined> {
  let press: string | undefined;
  const send = async () => (await (mark === 'fav' ? api.unfavorite(key) : api.unlist(key))).undo;
  const got = (id: unknown) => (press = id as string);
  const ok = await marks.set(mark, key, false, send, STALE[mark === 'fav' ? 'favorites' : 'watchlist']!, got);
  return ok ? press : undefined;
}

// ---- taking away ----

/** Something taken away: gone from the screen now, from the server when the chance to undo has passed. */
export interface Removal {
  /** One name for it, such as `recording/12`. Read back with `marks.gone(id)`. */
  id: string;
  /** The sentence beside Undo. */
  say: string;
  /**
   * Of what somebody else can change while this waits, with the stamp it was pressed on: the server keeps one that differs.
   * `after`: what this tab had written of it by the press (followed).
   */
  send: (o: { keepalive: boolean; after: string[] }) => Promise<void>;
  /** What is old once it is gone. */
  stale: string[];
  /**
   * What is heard of it meanwhile, so that the Undo does not stand beside what is no longer so: '' once it is gone, a
   * sentence once it was changed, and then it is left as it is. Undefined while it is as it was, and while nobody can tell.
   */
  moved?: () => string | undefined;
}

/**
 * For `Removal.moved`, of things that go by a stamp: '' once all of them are gone, `say` of as many as are left once none
 * is as it was pressed on. While one is, the Undo still speaks of it.
 */
export function since<D, X extends { id: unknown; stamp?: string }>(
  list: { confirmed: boolean; data: D | undefined },
  all: (now: D) => X[],
  was: X[],
  say: (left: number) => string,
): () => string | undefined {
  return () =>
    read(list, (data) => {
      const now = was.map((w) => all(data).find((x) => x.id === w.id));
      if (now.some((x, i) => x && x.stamp === was[i]!.stamp)) return undefined;
      const left = now.filter(Boolean).length;
      return left ? say(left) : '';
    });
}

/** Takes something away with a way back. Deleting cannot be undone on the server, so it is told a little later. */
export function remove(removal: Removal): void {
  const { id, moved } = removal;
  const who = session.profile?.id;
  marks.keep(id); // one that was waiting already starts over
  marks.taken.set(id, true);
  const after = followed(id);
  const action = { label: 'Undo', run: () => marks.keep(id) };
  const note = notices.say(removal.say, { stay: 6000, about: [id], action });
  const send = async (leaving: boolean) => {
    clearTimeout(timer);
    marks.unsent.delete(id);
    // A notice that was being read is still there: its Undo could take nothing back from here on.
    notices.close(note);
    try {
      // It waited as this person's, who may have been switched away from in another tab: as in `queue`.
      if (session.profile?.id !== who)
        throw new ApiError(0, 'profile', "Your change wasn't saved, because the profile changed.");
      await removal.send({ keepalive: leaving, after });
      if (!leaving) invalidate(...removal.stale);
    } catch (err) {
      marks.taken.delete(id);
      notices.fail(err);
      // It was kept: what it is now is read, so that the next press speaks of that.
      if (err instanceof ApiError && err.code === 'changed') invalidate(...removal.stale);
    }
  };
  const timer = setTimeout(() => void send(false), 6200);
  marks.unsent.set(id, { timer, send });
  if (!moved) return;
  // Changed since the press, or by a write of this tab's own that it was pressed after: the server knows which. Only that
  // all of it is gone can be told from here then.
  const told = () => {
    const why = moved();
    return why && after.length ? undefined : why;
  };
  // This removal, and not one that was asked for again since.
  const waits = () => marks.taken.has(id) && marks.unsent.get(id)?.timer === timer;
  holds(
    () => waits() && told() === undefined,
    () => {
      const why = waits() ? told() : undefined;
      if (why === undefined) return;
      marks.keep(id);
      if (why) notices.say(why);
    },
  );
}
