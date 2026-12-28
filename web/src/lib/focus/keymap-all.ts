import { GLOBAL_KEYS } from './keymap';
import { GUIDE_KEYS } from './keymap-guide';
import { PLAYER_KEYS } from './keymap-player';

/** All of them, for the page that lists them. */
export const KEYMAP = [...GLOBAL_KEYS, ...GUIDE_KEYS, ...PLAYER_KEYS] as const;
