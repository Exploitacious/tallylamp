import type { ActionId } from './keymap';

/** What each key does, for the lists of keys. Apart from the keys themselves, because the first screen needs only those. */
export const KEYWORDS: Record<ActionId, { group: string; label: string }> = {
  search: { group: 'Everywhere', label: 'Search' },
  help: { group: 'Everywhere', label: 'This list' },
  back: { group: 'Everywhere', label: 'Back, or close what is open' },
  menu: { group: 'Everywhere', label: 'More for what is selected' },
  house: { group: 'Everywhere', label: 'What the house is watching' },
  goGuide: { group: 'Everywhere', label: 'Guide' },
  digit: { group: 'Everywhere', label: 'Type a channel number' },
  openPlayer: { group: 'Everywhere', label: 'Bring the picture back up' },
  mediaToggle: { group: 'Everywhere', label: 'Play or pause' },
  mediaStop: { group: 'Everywhere', label: 'Stop' },
  now: { group: 'Guide', label: 'Jump to now' },
  tonight: { group: 'Guide', label: 'Jump to tonight' },
  dayNext: { group: 'Guide', label: 'A day ahead' },
  dayPrev: { group: 'Guide', label: 'A day back' },
  pageDown: { group: 'Guide', label: 'A page of channels down' },
  pageUp: { group: 'Guide', label: 'A page of channels up' },
  filter: { group: 'Guide', label: 'Filter channels, or just type a name' },
  star: { group: 'Guide', label: 'Star the channel' },
  recordProgram: { group: 'Guide', label: 'Record the program, or stop that' },
  details: { group: 'Guide', label: 'All about the program' },
  scopes: { group: 'Guide', label: 'Other channels' },
  toggle: { group: 'Playing', label: 'Play or pause' },
  skipBack: { group: 'Playing', label: 'Back 10 seconds' },
  skipAhead: { group: 'Playing', label: 'Ahead 30 seconds' },
  nudgeBack: { group: 'Playing', label: 'Back 5 seconds' },
  nudgeAhead: { group: 'Playing', label: 'Ahead 5 seconds' },
  up: { group: 'Playing', label: 'Next channel, or louder in a movie' },
  down: { group: 'Playing', label: 'Previous channel, or quieter in a movie' },
  channelUp: { group: 'Channels', label: 'Channel up' },
  channelDown: { group: 'Channels', label: 'Channel down' },
  channels: { group: 'Channels', label: 'Channel list over the picture' },
  last: { group: 'Channels', label: 'Back to the last channel' },
  mute: { group: 'Playing', label: 'Mute' },
  fullscreen: { group: 'Playing', label: 'Full screen' },
  pip: { group: 'Playing', label: 'Picture in picture' },
  captions: { group: 'Playing', label: 'Subtitles' },
  audio: { group: 'Playing', label: 'Audio' },
  quality: { group: 'Playing', label: 'Quality and copy' },
  favorite: { group: 'Channels', label: 'Star the channel' },
  record: { group: 'Playing', label: 'Record or keep' },
  skip: { group: 'Playing', label: 'Skip, or add to the watchlist' },
  next: { group: 'Playing', label: 'Next episode' },
  live: { group: 'Channels', label: 'Jump to live' },
  info: { group: 'Playing', label: 'What the picture really is' },
};

/**
 * What a key does, as the lists of keys say it. The seconds a skip goes are the person's own, so both lists, the sheet of the
 * player and Settings, take their words from here.
 */
export const keyLabel = (id: ActionId, own: { skipBack: number; skipAhead: number }): string =>
  id === 'skipBack'
    ? `Back ${own.skipBack} seconds`
    : id === 'skipAhead'
      ? `Ahead ${own.skipAhead} seconds`
      : KEYWORDS[id].label;
