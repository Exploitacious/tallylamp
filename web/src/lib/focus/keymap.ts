import type { GUIDE_KEYS } from './keymap-guide';
import type { PLAYER_KEYS } from './keymap-player';

/**
 * Every key the app answers to: here those that work everywhere, and those of the guide and of the player in files that come with
 * those pages, because everything in here is part of the first script. Handlers bind to the ids (`keys.bind`); the help sheet is
 * drawn from the tables with the words in keywords.ts, so a key that is in none of them does not exist.
 *
 * Names are `KeyboardEvent.key` values, with letters in lower case, `Space` for the space bar, `Mod` for Ctrl or Cmd and the
 * remote-control names from `NAMES` in keys.ts. Order matters only within one scope.
 */
export type Scope = 'global' | 'guide' | 'player';

export interface Binding {
  id: string;
  scope: Scope;
  keys: readonly string[];
  /** Works, but is not worth a line in the help sheet. */
  quiet?: boolean;
  /** Fires again while the key is held. */
  repeat?: boolean;
}

export const GLOBAL_KEYS = [
  { id: 'search', scope: 'global', keys: ['/', 'Mod+k', 'Search'] },
  { id: 'help', scope: 'global', keys: ['?'] },
  { id: 'back', scope: 'global', keys: ['Escape', 'Back'] },
  { id: 'menu', scope: 'global', keys: ['Shift+F10', 'ContextMenu', '.'] },
  { id: 'house', scope: 'global', keys: ['h'] },
  { id: 'goGuide', scope: 'global', keys: ['e', 'Guide'] },
  { id: 'digit', scope: 'global', keys: ['0', '1', '2', '3', '4', '5', '6', '7', '8', '9'] },
  { id: 'openPlayer', scope: 'global', keys: ['Enter+Shift', 'v'] },
  { id: 'mediaToggle', scope: 'global', keys: ['MediaPlayPause', 'MediaPlay', 'MediaPause'], quiet: true },
  { id: 'mediaStop', scope: 'global', keys: ['MediaStop'], quiet: true },
] as const satisfies readonly Binding[];

export type ActionId = (typeof GLOBAL_KEYS | typeof GUIDE_KEYS | typeof PLAYER_KEYS)[number]['id'];
