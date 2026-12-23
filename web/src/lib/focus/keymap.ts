/**
 * Every key the app answers to, in one table. Handlers bind to the ids (`keys.bind`); the help sheet is drawn from it with the words in
 * keywords.ts, so a key that is not here does not exist.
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

export const KEYMAP = [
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

  { id: 'now', scope: 'guide', keys: ['n', 'Home', 'ColorGreen'] },
  { id: 'tonight', scope: 'guide', keys: ['t'] },
  { id: 'dayNext', scope: 'guide', keys: ['Shift+ArrowRight', 'MediaTrackNext'] },
  { id: 'dayPrev', scope: 'guide', keys: ['Shift+ArrowLeft', 'MediaTrackPrevious'] },
  { id: 'pageDown', scope: 'guide', keys: ['PageDown', 'ChannelDown'], repeat: true },
  { id: 'pageUp', scope: 'guide', keys: ['PageUp', 'ChannelUp'], repeat: true },
  { id: 'filter', scope: 'guide', keys: ['f'] },
  { id: 'star', scope: 'guide', keys: ['b', 'ColorYellow'] },
  { id: 'recordProgram', scope: 'guide', keys: ['r', 'MediaRecord', 'ColorRed'] },
  { id: 'details', scope: 'guide', keys: ['i', 'Info'] },
  { id: 'scopes', scope: 'guide', keys: ['ColorBlue'], quiet: true },

  { id: 'toggle', scope: 'player', keys: ['Space', 'k', 'MediaPlayPause', 'MediaPlay', 'MediaPause'] },
  { id: 'skipBack', scope: 'player', keys: ['j', 'MediaRewind'], repeat: true },
  { id: 'skipAhead', scope: 'player', keys: ['l', 'MediaFastForward'], repeat: true },
  { id: 'nudgeBack', scope: 'player', keys: ['ArrowLeft'], repeat: true },
  { id: 'nudgeAhead', scope: 'player', keys: ['ArrowRight'], repeat: true },
  { id: 'up', scope: 'player', keys: ['ArrowUp'], repeat: true },
  { id: 'down', scope: 'player', keys: ['ArrowDown'], repeat: true },
  { id: 'channelUp', scope: 'player', keys: ['PageUp', 'ChannelUp', 'MediaTrackNext'], repeat: true },
  { id: 'channelDown', scope: 'player', keys: ['PageDown', 'ChannelDown', 'MediaTrackPrevious'], repeat: true },
  { id: 'channels', scope: 'player', keys: ['g', 'Guide'] },
  { id: 'last', scope: 'player', keys: ['z', 'Backspace', 'Last'] },
  { id: 'mute', scope: 'player', keys: ['m', 'AudioVolumeMute'] },
  { id: 'fullscreen', scope: 'player', keys: ['f'] },
  { id: 'pip', scope: 'player', keys: ['p'] },
  { id: 'captions', scope: 'player', keys: ['c', 'Subtitle'] },
  { id: 'audio', scope: 'player', keys: ['a'] },
  { id: 'quality', scope: 'player', keys: ['q'] },
  { id: 'favorite', scope: 'player', keys: ['b', 'ColorYellow'] },
  { id: 'record', scope: 'player', keys: ['r', 'MediaRecord', 'ColorRed'] },
  { id: 'skip', scope: 'player', keys: ['s'] },
  { id: 'next', scope: 'player', keys: ['n'] },
  { id: 'live', scope: 'player', keys: ['End'] },
  { id: 'info', scope: 'player', keys: ['i', 'Info'] },
] as const satisfies readonly Binding[];

export type ActionId = (typeof KEYMAP)[number]['id'];
