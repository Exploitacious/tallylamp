import { api, data, invalidate, notices, type Scope } from '../api';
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
    if (s.id.startsWith('list:') || s.kind === 'house') out.lists.push(s);
    else if (s.kind === 'personal' || s.kind === 'lineup') out.mine.push(s);
    else if (s.kind === 'country') out.countries.push(s);
    else if (s.kind === 'group') out.groups.push(s);
    else out.kinds.push(s);
  }
  return out;
}

const changed = () => invalidate('lists', 'scopes', 'library', 'guide');

/** Puts a channel in a list or takes it out: at once here, and back again when the server refuses. */
export async function setInList(list: Scope, key: string, on: boolean): Promise<void> {
  const before = list.keys ?? [];
  const keys = on ? [...before.filter((k) => k !== key), key] : before.filter((k) => k !== key);
  const show = (k: string[]) =>
    data.lists().patch((all) => all.map((l) => (l.id === list.id ? { ...l, keys: k, count: k.length } : l)));
  show(keys);
  try {
    await later.saveList(list.id, list.name, keys);
    changed();
  } catch (err) {
    show(before);
    notices.fail(err);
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
  try {
    const list = (await api.lists()).find((l) => l.id === id);
    await later.saveList(id, name, list?.keys ?? []);
    changed();
    return true;
  } catch (err) {
    notices.fail(err);
    return false;
  }
}
/** Gone at once, with a way back: the same list is made again. */
export async function removeList(id: string): Promise<boolean> {
  try {
    const list = (await api.lists()).find((l) => l.id === id);
    await later.removeList(id);
    changed();
    if (list)
      notices.say(`The list ${list.name} is gone.`, {
        action: { label: 'Undo', run: () => void addList(list.name, list.keys ?? []) },
      });
    return true;
  } catch (err) {
    notices.fail(err);
    return false;
  }
}
