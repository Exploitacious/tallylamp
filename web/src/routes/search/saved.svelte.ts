import { marks, type Card } from '../../lib/api';
import { cardMenu } from '../../lib/menus';
import { programKey, saveProgram } from '../../lib/record';
import type { MenuItems } from '../../lib/ui/menu.svelte';

/** Programs saved for later from the answers of a search. A program goes by its channel and start, so it is marked by that. */
export const canSave = (c: Card): boolean => c.kind === 'program' && !!c.starts;
export const isSaved = (c: Card): boolean =>
  marks.listed({ key: programKey(c.key, c.starts ?? 0), listed: !!c.listed });
/** What the button says, in a menu and beside an answer. */
export const saveLabel = (c: Card): string => (isSaved(c) ? 'Remove from watchlist' : 'Add to watchlist');

export function toggleSaved(c: Card): void {
  void saveProgram(c.key, c.starts ?? 0, c.title, !isSaved(c));
}

/** The menu of an answer: that of its card, and for a program the watchlist. */
export function answerMenu(c: Card): MenuItems {
  const saved = isSaved(c);
  return [
    ...cardMenu(c),
    canSave(c) && {
      label: saveLabel(c),
      icon: saved ? 'check' : 'plus',
      run: () => void saveProgram(c.key, c.starts ?? 0, c.title, !saved),
    },
  ];
}
