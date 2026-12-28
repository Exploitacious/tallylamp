import type { Binding } from './keymap';

/** The keys of the player (keymap.ts). */
export const PLAYER_KEYS = [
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
