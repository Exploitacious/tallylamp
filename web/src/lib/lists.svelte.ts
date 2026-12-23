import { api, data, invalidate, marks, notices, type Library, type Scope } from './api';

/** A person's own lists of channels, and the sheets that ask about them. The sheets are drawn by the frame, so any menu can open them. */
class Lists {
  /** Channels somebody wants to put on a list. */
  adding = $state.raw<{ keys: string[]; what: string } | undefined>(undefined);
  /** The list being given another name. */
  naming = $state.raw<Scope | undefined>(undefined);

  /** `what`: the channel's name, or "3 channels". */
  add(keys: string[], what: string): void {
    if (keys.length) this.adding = { keys, what };
  }

  /** Shows the change at once; when the server does not take it, the truth comes back with a sentence. */
  async save(list: Scope, keys: string[], name = list.name): Promise<boolean> {
    const put = (l: Scope): Scope => (l.id === list.id ? { ...l, name, keys, count: keys.length } : l);
    data.library().patch((l: Library) => ({ ...l, lists: l.lists.map(put) }));
    try {
      await api.saveList(list.id, name, keys);
      invalidate('library', 'lists', 'scopes', 'guide');
      return true;
    } catch (err) {
      invalidate('library', 'lists');
      notices.fail(err);
      return false;
    }
  }
  async create(name: string, keys: string[]): Promise<Scope | undefined> {
    try {
      const made = await api.addList(name, keys);
      data.library().patch((l: Library) => ({ ...l, lists: [...l.lists, { ...made, keys }] }));
      invalidate('library', 'lists', 'scopes');
      return made;
    } catch (err) {
      notices.fail(err);
      return undefined;
    }
  }
  remove(list: Scope): void {
    marks.remove({
      id: `list/${list.id}`,
      say: `The list ${list.name} is gone.`,
      send: (o) => api.removeList(list.id, o),
      stale: ['library', 'lists', 'scopes', 'guide'],
    });
  }
}
export const lists = new Lists();
