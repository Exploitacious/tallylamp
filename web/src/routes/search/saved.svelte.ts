import { SvelteMap } from 'svelte/reactivity';
import type { Card } from '../../lib/api';
import { cardMenu } from '../../lib/menus';
import { saveProgram } from '../../lib/record';
import type { MenuItems } from '../../lib/ui/menu.svelte';

/**
 * Programs saved for later from the answers of a search. A program goes by its channel and start, so the marks of films and shows
 * know nothing of it; what was just pressed stands until the answers are new.
 */
const pressed = new SvelteMap<Card, boolean>();

export const canSave = (c: Card): boolean => c.kind === 'program' && !!c.starts;
export const isSaved = (c: Card): boolean => pressed.get(c) ?? !!c.listed;
/** What the button says, in a menu and beside an answer. */
export const saveLabel = (c: Card): string => (isSaved(c) ? 'Remove from watchlist' : 'Add to watchlist');

export async function toggleSaved(c: Card): Promise<void> {
  const save = !isSaved(c);
  pressed.set(c, save);
  if (!(await saveProgram(c.key, c.starts ?? 0, c.title, save, (saved) => pressed.set(c, saved)))) pressed.delete(c);
}

/** The menu of an answer: that of its card, and for a program the watchlist. */
export const answerMenu = (c: Card): MenuItems => [
  ...cardMenu(c),
  canSave(c) && { label: saveLabel(c), icon: isSaved(c) ? 'check' : 'plus', run: () => void toggleSaved(c) },
];
