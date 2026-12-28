import { read } from '../holds.svelte';
import { look } from '../look.svelte';
import { invalidate } from './cache.svelte';
import { ApiError } from './client';
import { later, type ListEdit } from './later';
import { arrived, leave } from './leftover';
import { data } from './resources';
import { house, marks, notices, session, STALE } from './stores.svelte';
import { remove, said, takeBack, tell, written } from './turns';
import type * as T from './types';

/**
 * What a person does from a page, a sheet or a menu: to their marks and lists, to their preferences, to who is here and to the
 * line. Apart from the stores, which the first screen reads from the start, as later.ts is apart from the routes: nothing here is
 * asked for before something that loads later.
 */

/** Out of every list. Search still finds it. */
export function setHidden(key: string, name?: string): void {
  let press = '';
  const send = async () => (await later.hide(key)).undo;
  const stale = STALE['hidden']!;
  void marks
    .set('hidden', key, true, send, stale, (id) => (press = id as string))
    .then((ok) => {
      if (ok && name) said(`${name} is hidden. Search still finds it.`, 'hidden', key, false, press, stale);
    });
}
/**
 * A film, an episode, or a whole show: that replaces what was said about its episodes, and their places. Only the server
 * knows all of that, so Undo asks it to give back what this press wrote over.
 */
export function setSeen(key: string, on: boolean, name?: string): void {
  let press = '';
  const send = async () => (await later.setSeen(key, on)).undo;
  void marks
    .set('seen', key, on, send, STALE['seen']!, (id) => (press = id as string))
    .then((ok) => {
      if (!ok || !name) return;
      const say = on ? `${name} is marked as watched.` : `${name} is marked as not watched.`;
      const back = () => void takeBack(press, [{ mark: 'seen', key }], STALE['seen']!);
      tell(say, back, [`seen/${key}`]);
    });
}
/** Many episodes at once, in one press: Undo gives all of them back as they were. */
export async function setSeenAll(keys: string[], on: boolean, say?: string): Promise<void> {
  if (!keys.length) return;
  let press = '';
  const send = async () => (await later.setSeenAll(keys, on)).undo;
  const ok = await marks.set('seen', keys, on, send, STALE['seen']!, (id) => (press = id as string));
  if (!ok || !say) return;
  const marked = keys.map((key) => ({ mark: 'seen' as const, key }));
  const about = keys.map((k) => `seen/${k}`);
  tell(say, () => void takeBack(press, marked, STALE['seen']!), about);
}
export function setFollow(team: string, on: boolean, name?: string): void {
  let press = '';
  const send = async () => (on ? await later.setFollow(team, true) : (await later.unfollow(team)).undo);
  void marks
    .set('followed', team, on, send, STALE['follows']!, (id) => (press = id as string))
    .then((ok) => {
      if (!ok || !name) return;
      const about = [`followed/${team}`];
      if (on) tell(`You'll see ${name} first in Events.`, undefined, about, 'good');
      else {
        const back = () => void takeBack(press, [{ mark: 'followed', key: team, back: true }], STALE['follows']!);
        tell(`You're not following ${name} anymore.`, back, about);
      }
    });
}
/** Takes something out of Continue watching. */
export function removeProgress(key: string, name: string): void {
  remove({
    id: `progress/${key}`,
    say: `Removing ${name} from Continue watching.`,
    send: (o) => later.forgetProgress(key, o),
    stale: ['home', 'library', 'title'],
  });
}

// ---- lists (the sheets ask about them: lists.svelte.ts) ----

/** Shows the change at once; when the server does not take it, the truth comes back with a sentence. */
export function saveList(list: T.Scope, keys: string[]): Promise<boolean> {
  return sendList(
    list,
    () => ({ keys }),
    () => later.saveList(list.id, list.name, keys, list.keys ?? []),
  );
}
/** The same for a change of what the list is by now (`later.editList`): a name, or channels taken off or put back. */
export function editList(list: T.Scope, edit: ListEdit, speaks?: string[]): Promise<boolean> {
  return sendList(list, edit, () => later.editList(list.id, edit, speaks));
}
async function sendList(list: T.Scope, edit: ListEdit, send: () => Promise<unknown>): Promise<boolean> {
  const put = (l: T.Scope): T.Scope => {
    if (l.id !== list.id) return l;
    const to = { ...l, ...edit(l) };
    return { ...to, count: to.keys?.length ?? to.count };
  };
  data.library().patch((l: T.Library) => ({ ...l, lists: l.lists.map(put) }));
  try {
    await send();
    invalidate('library', 'lists', 'scopes', 'guide');
    return true;
  } catch (err) {
    invalidate('library', 'lists');
    notices.fail(err);
    return false;
  }
}
export async function createList(name: string, keys: string[]): Promise<T.Scope | undefined> {
  try {
    const made = await later.addList(name, keys);
    data.library().patch((l: T.Library) => ({ ...l, lists: [...l.lists, { ...made, keys }] }));
    invalidate('library', 'lists', 'scopes');
    return made;
  } catch (err) {
    notices.fail(err);
    return undefined;
  }
}
export function removeList(list: T.Scope): void {
  remove({
    id: `list/${list.id}`,
    say: `Deleting the list ${list.name}.`,
    send: (o) => later.removeList(list.id, o),
    stale: ['library', 'lists', 'scopes', 'guide'],
    anew: () => data.library().refresh(),
    moved: () =>
      read(data.library(), (all) => {
        const now = all.lists.find((l) => l.id === list.id);
        if (!now) return '';
        const same = now.name === list.name && (!list.keys || `${now.keys}` === `${list.keys}`);
        return same ? undefined : `${list.name} was changed meanwhile, so it was not deleted.`;
      }),
  });
}

// ---- who is here, how they like it, and the line ----

/**
 * Preferences are saved one after another for each profile, and only what was chosen, which the server lays over the rest.
 * So an answer can never put back an older choice: what is chosen while a save is on its way goes with the next one, and
 * stays on screen over whatever any answer says until the server has it. Only a page that is left sends two beside each other
 * (`leaving`): each save says which press it came from, so that the server can tell the older one whichever gets there first.
 */
interface Queue {
  /** Chosen and not yet sent. */
  unsent: Partial<T.Prefs>;
  /** On its way. */
  sent: Partial<T.Prefs>;
  /** What the server has for everything above: where a refused choice goes back to. */
  had: Partial<T.Prefs>;
  /** The number of the latest press among what was chosen. */
  press: number;
  done: Promise<boolean>;
}
const queues = new Map<string, Queue>();

/** Ever growing on this device, also from one load of the page to the next and from tab to tab: the time, never twice. */
let lastPress = 0;
const nextPress = () => (lastPress = Math.max(Date.now(), lastPress + 1));

/** Whose lists and pages change with which preference. How things look changes none of them. */
const PAGES = /lang|follow|without|home|pict|sound|subtitles\b|When/i;
const GUIDE = /favsFirst|groups|watchedFrom/;

/**
 * Changes preferences: at once here, then on the server. False when the server did not take it, which has then been said.
 * `server`: what the server has, where the screen already shows something else (a choice carried over a reload), so that a
 * refusal goes back to that and not to what is on screen.
 */
export function setPrefs(change: Partial<T.Prefs>, server?: T.Prefs): Promise<boolean> {
  const who = session.profile?.id ?? '';
  const waiting = queues.get(who);
  const q = waiting ?? { unsent: {}, sent: {}, had: {}, press: 0, done: Promise.resolve(true) };
  for (const k of Object.keys(change) as (keyof T.Prefs)[])
    if (!(k in q.had)) Object.assign(q.had, { [k]: (server ?? session.prefs)[k] });
  Object.assign(q.unsent, change);
  q.press = nextPress();
  show({ ...session.prefs, ...change });
  if (!waiting) {
    queues.set(who, q);
    watchLeaving();
    q.done = drain(who, q);
  }
  // An older save that was refused says nothing about this one: what it chose may well be the server's by now.
  const stands = () => Object.entries(change).every(([k, v]) => session.prefs[k as keyof T.Prefs] === v);
  return q.done.then((all) => all || stands());
}

function show(prefs: T.Prefs): void {
  session.prefs = prefs;
  look.follow(prefs);
}

/** An answer's preferences, with what was chosen here and is not there yet. */
function chosen(profile: string | undefined, prefs: T.Prefs): T.Prefs {
  const q = queues.get(profile ?? '');
  return q ? { ...prefs, ...q.sent, ...q.unsent } : prefs;
}

async function drain(who: string, q: Queue): Promise<boolean> {
  let all = true;
  await Promise.resolve(); // what one press changes goes together
  while (Object.keys(q.unsent).length) {
    if ((session.profile?.id ?? '') !== who) {
      // The server would give it to whoever is here now.
      notices.say("Your change wasn't saved, because the profile changed.", { kind: 'warn' });
      all = false;
      break;
    }
    q.sent = q.unsent;
    q.unsent = {};
    const keys = Object.keys(q.sent) as (keyof T.Prefs)[];
    try {
      const body = { ...q.sent, press: q.press };
      const saved = await later.savePrefs(body, { keepalive: true });
      q.sent = {};
      for (const k of keys)
        if (k in q.unsent) Object.assign(q.had, { [k]: saved[k] });
        else delete q.had[k];
      if ((session.profile?.id ?? '') === who) {
        show(chosen(who, saved));
        if (session.boot) session.boot = { ...session.boot, prefs: session.prefs };
      }
      const said = keys.join();
      if (PAGES.test(said)) invalidate('home', 'browse', 'shelves', 'events', 'search', 'title', 'scopes');
      if (GUIDE.test(said)) invalidate('scopes', 'guide');
    } catch (err) {
      all = false;
      q.sent = {};
      const back: Partial<T.Prefs> = {};
      // What was chosen again meanwhile is still on its way and stays.
      for (const k of keys)
        if (!(k in q.unsent)) {
          Object.assign(back, { [k]: q.had[k] });
          delete q.had[k];
        }
      if ((session.profile?.id ?? '') === who) show({ ...session.prefs, ...back });
      notices.fail(err);
    }
  }
  queues.delete(who);
  arrived();
  return all;
}

/** Every change that is on its way or waiting is with the server, or has been said not to be. */
export async function prefsSaved(): Promise<void> {
  await Promise.all([...queues.values()].map((q) => q.done));
}

/** A reload or a closed tab: what still waits its turn is sent now, and the browser finishes it without the page. */
function leaving(): void {
  const q = queues.get(session.profile?.id ?? '');
  if (!q || !Object.keys(q.unsent).length) return;
  const body = { ...q.unsent, press: q.press };
  later.savePrefs(body, { keepalive: true }).catch((err: unknown) => notices.fail(err));
  q.sent = { ...q.sent, ...q.unsent };
  q.unsent = {};
}
let watching = false;
function watchLeaving(): void {
  session.chosen = chosen;
  if (watching) return;
  watching = true;
  // What waits and what is on its way, for the page that opens next: a reload asks before either has landed.
  addEventListener('pagehide', () => {
    const who = session.profile?.id ?? '';
    const q = queues.get(who);
    if (q) leave(who, { ...q.sent, ...q.unsent });
  });
  addEventListener('pagehide', leaving);
}

export async function chooseProfile(id: string, pin?: string): Promise<void> {
  // What still waits is this person's: the server has it before the next one is there.
  await Promise.all([marks.flush(), prefsSaved(), written()]);
  const boot = await later.chooseProfile(pin === undefined ? { id } : { id, pin });
  session.apply(boot);
}
export async function signOut(): Promise<void> {
  await Promise.all([marks.flush(), prefsSaved(), written()]);
  try {
    await later.signOut();
  } catch (err) {
    notices.fail(err);
    return;
  }
  await session.leave();
}
export async function answerPrompt(p: T.Prompt, option: T.PromptOption): Promise<void> {
  house.withdraw(p.id);
  try {
    await later.answer(p.id, option.id);
  } catch (err) {
    // Too late, or answered on another screen: the question is gone either way.
    if (err instanceof ApiError && err.status === 410) return;
    house.ask(p); // the answer never arrived: it can be given again
    notices.fail(err);
  }
}
export async function stopLine(): Promise<void> {
  try {
    await later.stopLine(house.line.holder);
  } catch (err) {
    notices.fail(err);
  }
}
