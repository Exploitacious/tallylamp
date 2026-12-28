import type { Binding } from './keymap';

/** The keys of the guide (keymap.ts). */
export const GUIDE_KEYS = [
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
] as const satisfies readonly Binding[];
