import { look } from '../look.svelte';
import { invalidate } from './cache.svelte';
import { ApiError } from './client';
import { later } from './later';
import { data } from './resources';
import { house, marks, notices, session } from './stores.svelte';
import type * as T from './types';

/**
 * What a person does from a page, a sheet or a menu: to their marks and lists, to their preferences, to who is here and to the
 * line. Apart from the stores, which the first screen reads from the start, as later.ts is apart from the routes: nothing here is
 * asked for before something that loads later.
 */

/** Out of every list. Search still finds it. */
export function setHidden(key: string, on: boolean, name?: string): void {
  void marks.set('hidden', key, on, () => later.setHidden(key, on), ['guide', 'home', 'scopes', 'library']);
  if (on && name) marks.undo(`${name} is hidden. Search still finds it.`, () => setHidden(key, false));
}
/** A film, an episode, or a whole show: that replaces what was said about its episodes. */
export function setSeen(key: string, on: boolean, name?: string): void {
  for (const k of [...marks.over.keys()]) if (k.startsWith(`seen/${key}/`)) marks.over.delete(k);
  void marks.set('seen', key, on, () => later.setSeen(key, on), ['library', 'home', 'title', 'history']);
  if (name)
    marks.undo(on ? `${name} is marked as watched.` : `${name} is marked as not watched.`, () => setSeen(key, !on));
}
/** Many episodes at once. Hand it only the ones that change, so Undo puts back exactly what was there. */
export async function setSeenAll(keys: string[], on: boolean, say?: string): Promise<void> {
  if (!keys.length) return;
  const before = keys.map((k) => marks.over.get(`seen/${k}`) as boolean | undefined);
  for (const k of keys) marks.over.set(`seen/${k}`, on);
  if (say) marks.undo(say, () => void setSeenAll(keys, !on));
  try {
    await later.setSeenAll(keys, on);
    invalidate('library', 'home', 'title', 'history');
  } catch (err) {
    keys.forEach((k, i) => {
      if (before[i] === undefined) marks.over.delete(`seen/${k}`);
      else marks.over.set(`seen/${k}`, before[i]);
    });
    notices.fail(err);
  }
}
export function setFollow(team: string, on: boolean, name?: string): void {
  void marks.set('followed', team, on, () => later.setFollow(team, on), ['library', 'home', 'events']);
  if (name && on) notices.say(`You'll see ${name} first in Events.`, { kind: 'good' });
  if (name && !on) marks.undo(`You're not following ${name} anymore.`, () => setFollow(team, true));
}
/** Takes something out of Continue watching. */
export function removeProgress(key: string, name: string): void {
  marks.remove({
    id: `progress/${key}`,
    say: `${name} is out of Continue watching.`,
    send: (o) => later.forgetProgress(key, o),
    stale: ['home', 'library', 'title'],
  });
}

// ---- lists (the sheets ask about them: lists.svelte.ts) ----

/** Shows the change at once; when the server does not take it, the truth comes back with a sentence. */
export async function saveList(list: T.Scope, keys: string[], name = list.name): Promise<boolean> {
  const put = (l: T.Scope): T.Scope => (l.id === list.id ? { ...l, name, keys, count: keys.length } : l);
  data.library().patch((l: T.Library) => ({ ...l, lists: l.lists.map(put) }));
  try {
    await later.saveList(list.id, name, keys);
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
  marks.remove({
    id: `list/${list.id}`,
    say: `The list ${list.name} is gone.`,
    send: (o) => later.removeList(list.id, o),
    stale: ['library', 'lists', 'scopes', 'guide'],
  });
}

// ---- who is here, how they like it, and the line ----

let saving: ReturnType<typeof setTimeout> | undefined;
/** Changes a preference: at once here, a moment later on the server. */
export function setPrefs(change: Partial<T.Prefs>): void {
  const before = session.prefs;
  session.prefs = { ...before, ...change };
  look.follow(session.prefs);
  clearTimeout(saving);
  saving = setTimeout(async () => {
    try {
      session.prefs = await later.savePrefs(session.prefs);
      if (session.boot) session.boot = { ...session.boot, prefs: session.prefs };
      // Only how things look does not change what is on the pages.
      if (/lang|follow|without|home|spoil|pict|sound|subtitles\b|When/.test(Object.keys(change).join()))
        invalidate('home', 'browse', 'shelves', 'events', 'search', 'title', 'scopes');
    } catch (err) {
      session.prefs = before;
      look.follow(before);
      notices.fail(err);
    }
  }, 400);
}
export async function chooseProfile(id: string, pin?: string): Promise<void> {
  await marks.flush(); // what still waits for Undo is this person's: the server has it before the next one is there
  const boot = await later.chooseProfile(pin === undefined ? { id } : { id, pin });
  session.apply(boot);
}
export async function signOut(): Promise<void> {
  await marks.flush();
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
    if (!(err instanceof ApiError && err.status === 410)) notices.fail(err);
  }
}
export async function stopLine(): Promise<void> {
  try {
    await later.stopLine(house.line.holder);
  } catch (err) {
    notices.fail(err);
  }
}
