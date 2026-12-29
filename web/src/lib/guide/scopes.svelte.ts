import { data, invalidate, marks, notices, type Scope } from '../api';
import { later } from '../api/later';

/** The ways to slice the channels, sorted into the groups a person thinks in, and the lists they made themselves. */
export interface Slices {
  mine: Scope[];
  lists: Scope[];
  kinds: Scope[];
  countries: Scope[];
  groups: Scope[];
}
export function slice(all: readonly Scope[]): Slices {
  const out: Slices = { mine: [], lists: [], kinds: [], countries: [], groups: [] };
  for (const s of all) {
    if (marks.gone(`list/${s.id}`)) continue; // deleted, with the time to undo it still running
    if (s.id.startsWith('list:') || s.kind === 'house') out.lists.push(s);
    else if (s.kind === 'personal' || s.kind === 'lineup') out.mine.push(s);
    else if (s.kind === 'country') out.countries.push(s);
    else if (s.kind === 'group') out.groups.push(s);
    else out.kinds.push(s);
  }
  return out;
}

const changed = () => invalidate('lists', 'scopes', 'library', 'guide');

/** Puts a channel in a list or takes it out: at once here, and back again when the server refuses (false). */
export async function setInList(list: Scope, key: string, on: boolean): Promise<boolean> {
  const before = list.keys ?? [];
  const put = (had: string[]) => [...had.filter((k) => k !== key), ...(on ? [key] : [])];
  const keys = put(before);
  const show = (k: string[], from?: string[]) =>
    data
      .lists()
      .patch((all) =>
        all.map((l) => (l.id === list.id && (!from || l.keys === from) ? { ...l, keys: k, count: k.length } : l)),
      );
  show(keys);
  try {
    // Of the list as it is by then, not as this sheet read it: what somebody else put on it stays, and its name.
    await later.editList(list.id, (now) => ({ keys: put(now.keys ?? []) }), [`list/${list.id}/${key}`]);
    changed();
    return true;
  } catch (err) {
    show(before, keys); // not over a later press
    changed(); // with two presses under way, only the server knows what "before" was
    notices.fail(err);
    return false;
  }
}
export async function addList(name: string, keys: string[]): Promise<Scope | undefined> {
  try {
    const made = await later.addList(name, keys);
    data.lists().patch((all) => [...all, { ...made, keys }]);
    changed();
    return made;
  } catch (err) {
    notices.fail(err);
    return undefined;
  }
}
export async function renameList(id: string, name: string): Promise<boolean> {
  // At once: a channel that is put on it meanwhile is saved under the new name.
  data.lists().patch((all) => all.map((l) => (l.id === id ? { ...l, name } : l)));
  try {
    await later.renameList(id, name);
    changed();
    return true;
  } catch (err) {
    changed();
    notices.fail(err);
    return false;
  }
}
