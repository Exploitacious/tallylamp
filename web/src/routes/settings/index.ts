import type { Component } from 'svelte';
import type { IconName } from '../../lib/ui';

/** Every place in Settings and every single setting, so that one field can find them. What is not here cannot be found. */
export interface Section {
  id: string;
  name: string;
  /** What is in it, for the list on a phone. */
  about: string;
  icon: IconName;
  group: 'you' | 'house' | 'more';
  adult?: boolean;
  load: () => Promise<{ default: Component }>;
}
export const SECTIONS: Section[] = [
  {
    id: 'you',
    name: 'Look and playing',
    about: 'Theme, languages, subtitles, skipping',
    icon: 'person',
    group: 'you',
    load: () => import('./You.svelte'),
  },
  {
    id: 'likes',
    name: 'What you like',
    about: 'Picks, genres to leave out, what you said',
    icon: 'thumb',
    group: 'you',
    load: () => import('./Likes.svelte'),
  },
  {
    id: 'screen',
    name: 'This screen',
    about: 'Its name, TV mode, how much it draws',
    icon: 'desktop',
    group: 'you',
    load: () => import('./ThisScreen.svelte'),
  },
  {
    id: 'trakt',
    name: 'Trakt',
    about: 'What you watched, kept in your Trakt account',
    icon: 'check',
    group: 'you',
    adult: true,
    load: () => import('./Online.svelte'),
  },
  {
    id: 'people',
    name: 'People',
    about: 'Who watches here, PINs, what kids may see',
    icon: 'people',
    group: 'house',
    adult: true,
    load: () => import('./People.svelte'),
  },
  {
    id: 'screens',
    name: 'Screens',
    about: 'Every screen that is signed in, the house password, and the TV apps',
    icon: 'tv',
    group: 'house',
    adult: true,
    load: () => import('./Screens.svelte'),
  },
  {
    id: 'channels',
    name: 'Channels',
    about: 'Names, numbers, groups, locks, many at once',
    icon: 'channels',
    group: 'house',
    adult: true,
    load: () => import('./Channels.svelte'),
  },
  {
    id: 'lineup',
    name: 'Countries and languages',
    about: 'Languages, countries, your city',
    icon: 'globe',
    group: 'house',
    adult: true,
    load: () => import('./Lineup.svelte'),
  },
  {
    id: 'guides',
    name: 'Program guides',
    about: 'Listings for days ahead, free ones and your own',
    icon: 'guide',
    group: 'house',
    adult: true,
    load: () => import('./Guides.svelte'),
  },
  {
    id: 'connection',
    name: 'Connection',
    about: 'The server your channels come from',
    icon: 'channels',
    group: 'house',
    adult: true,
    load: () => import('./Connection.svelte'),
  },
  {
    id: 'storage',
    name: 'Storage and recording',
    about: 'Room for live, movies and recordings',
    icon: 'inHouse',
    group: 'house',
    adult: true,
    load: () => import('./Storage.svelte'),
  },
  {
    id: 'online',
    name: 'Online services',
    about: 'OpenSubtitles and Trakt, off until you turn them on',
    icon: 'globe',
    group: 'house',
    adult: true,
    load: () => import('./Online.svelte'),
  },
  {
    id: 'programs',
    name: 'Other programs',
    about: 'Keys for Home Assistant and scripts',
    icon: 'outside',
    group: 'house',
    adult: true,
    load: () => import('./Programs.svelte'),
  },
  {
    id: 'log',
    name: 'House log',
    about: 'Who watched what, and when',
    icon: 'clock',
    group: 'house',
    adult: true,
    load: () => import('./Log.svelte'),
  },
  {
    id: 'data',
    name: 'Your data',
    about: 'Export, import, clear your history',
    icon: 'fetch',
    group: 'more',
    load: () => import('./Data.svelte'),
  },
  {
    id: 'about',
    name: 'About',
    about: 'Version, counts, shortcuts, licenses',
    icon: 'info',
    group: 'more',
    load: () => import('./About.svelte'),
  },
];

/** One setting: where it is, what it is called there, and the other words people use for it. */
export interface Entry {
  id: string;
  section: string;
  name: string;
  words?: string;
}
export const ENTRIES: Entry[] = [
  {
    id: 'trakt-account',
    section: 'trakt',
    name: 'Connect your Trakt account',
    words: 'scrobble history watched watchlist sync',
  },
  {
    id: 'opensubtitles',
    section: 'online',
    name: 'OpenSubtitles',
    words: 'subtitles captions download search api key account',
  },
  { id: 'trakt-app', section: 'online', name: "The house's Trakt app", words: 'client id secret scrobble' },
  { id: 'theme', section: 'you', name: 'Theme', words: 'dark light black oled evening daylight look color' },
  { id: 'density', section: 'you', name: 'Spacing', words: 'density compact comfortable size rows' },
  { id: 'clock', section: 'you', name: '24-hour clock', words: 'time format military am pm' },
  { id: 'resume', section: 'you', name: 'Open on the last channel', words: 'start home launch' },
  { id: 'languages', section: 'you', name: 'Languages you watch in', words: 'audio english spanish french dub' },
  {
    id: 'follow',
    section: 'you',
    name: 'What lists show',
    words: 'foreign language hide leave out follow subtitled spoken dubbed english only everything',
  },
  { id: 'subtitles', section: 'you', name: 'Subtitles', words: 'captions cc closed text' },
  { id: 'subtitles-when', section: 'you', name: 'When subtitles are on', words: 'captions always foreign language' },
  { id: 'picture', section: 'you', name: 'Picture', words: '4k hdr uhd full hd 1080p quality data save resolution' },
  { id: 'sound', section: 'you', name: 'Sound', words: 'surround 5.1 7.1 stereo dolby audio speakers' },
  { id: 'subtitle-size', section: 'you', name: 'Subtitle size', words: 'captions bigger larger text' },
  { id: 'next', section: 'you', name: 'Play the next episode', words: 'autoplay auto next binge' },
  { id: 'skip', section: 'you', name: 'Skip buttons', words: 'back ahead forward rewind seconds jump' },
  { id: 'still', section: 'you', name: 'Still watching?', words: 'sleep idle ask timeout stop autoplay binge' },
  { id: 'spoilers', section: 'you', name: 'Show scores', words: 'spoilers results sports games' },
  { id: 'favs-first', section: 'you', name: 'Favorites first in every list', words: 'sort order guide star' },
  { id: 'groups-by', section: 'you', name: 'Order of the lists', words: 'groups rail sort guide categories' },
  { id: 'watch-time', section: 'you', name: 'Start the watch time over', words: 'reset most watched sort history' },
  { id: 'hidden-lists', section: 'you', name: 'Lists you hid', words: 'groups show again unhide bring back' },
  {
    id: 'picker',
    section: 'likes',
    name: 'What do you like?',
    words: 'picks recommendations suggestions taste movies shows',
  },
  { id: 'watched-genres', section: 'likes', name: 'What the picks go by', words: 'genres history taste picks' },
  { id: 'without', section: 'likes', name: 'Genres to leave out', words: 'hide genre horror skip block picks' },
  {
    id: 'said',
    section: 'likes',
    name: 'More like this and Not for me',
    words: 'thumbs rated liked disliked take back',
  },
  { id: 'start-over', section: 'likes', name: 'Start over', words: 'forget reset picks recommendations' },
  { id: 'name', section: 'screen', name: "This screen's name", words: 'rename device browser' },
  { id: 'trust', section: 'screen', name: 'Whose screen this is', words: 'personal shared kid trust pin' },
  { id: 'first', section: 'screen', name: 'This screen always comes first', words: 'line priority living room tv' },
  { id: 'tv', section: 'screen', name: 'TV mode', words: 'remote ten foot large arrows' },
  { id: 'still-screen', section: 'screen', name: 'Still watching? on this screen', words: 'sleep idle ask timeout' },
  { id: 'private', section: 'screen', name: 'Watch privately', words: 'incognito history hide secret' },
  { id: 'lean', section: 'screen', name: 'Draw less', words: 'performance slow lag animations shadows weak lean' },
  { id: 'people', section: 'people', name: 'Add or change a person', words: 'profile user pin kid child adult color' },
  { id: 'reach', section: 'people', name: 'What a kid may see', words: 'parental control child lock restrict' },
  {
    id: 'screens',
    section: 'screens',
    name: 'Screens that are signed in',
    words: 'devices sign out revoke remove first',
  },
  { id: 'password', section: 'screens', name: 'House password', words: 'change sign in login secret forgot' },
  { id: 'pair', section: 'screens', name: 'Let a new screen in', words: 'pair code qr tv add device' },
  { id: 'apps', section: 'screens', name: 'Names for TV apps', words: 'tivimate device living room shield address ip' },
  {
    id: 'many',
    section: 'channels',
    name: 'Change many channels at once',
    words: 'rename number logo hide lock copy move bulk several epg offset shift',
  },
  { id: 'groups', section: 'channels', name: 'Groups', words: 'categories rename order prefix sort provider lock' },
  { id: 'changed', section: 'channels', name: 'Channels you changed', words: 'restore original undo reset names' },
  { id: 'bring', section: 'channels', name: 'Favorites from another app', words: 'import tivimate m3u json move over' },
  { id: 'pin-time', section: 'screen', name: 'How long a PIN is good for', words: 'lock parental unlock always ask' },
  { id: 'pin-start', section: 'screen', name: 'Ask for a PIN before Tallylamp opens', words: 'lock parental start' },
  { id: 'pin-settings', section: 'screen', name: 'Ask for a PIN before the settings', words: 'lock parental' },
  { id: 'numbers', section: 'lineup', name: 'Channel numbers', words: 'provider playlist own' },
  { id: 'house-languages', section: 'lineup', name: "The house's languages", words: 'default english' },
  { id: 'countries', section: 'lineup', name: 'Countries', words: 'channels lineup usa uk canada' },
  {
    id: 'guides-list',
    section: 'guides',
    name: 'Program guides',
    words: 'epg xmltv listings schedule no listings guide data',
  },
  { id: 'guides-free', section: 'guides', name: 'Free guides', words: 'epg xmltv public community country add' },
  { id: 'guides-own', section: 'guides', name: 'A guide of your own', words: 'epg xmltv address url file add' },
  { id: 'city', section: 'lineup', name: 'Your city', words: 'local stations market affiliate zip' },
  {
    id: 'source',
    section: 'connection',
    name: 'Server address and login',
    words: 'dispatcharr xtream password url source',
  },
  { id: 'tv-login', section: 'connection', name: "The TV app's login", words: 'step aside tivimate stream limit' },
  { id: 'key', section: 'connection', name: 'Dispatcharr API key', words: 'admin token extras who is watching' },
  {
    id: 'files',
    section: 'connection',
    name: 'What is in the files',
    words: 'copies details picture sound 4k provider login probe',
  },
  {
    id: 'refresh',
    section: 'connection',
    name: 'Read the lists again',
    words: 'refresh sync update reload guide catalog',
  },
  { id: 'disk', section: 'storage', name: 'What is using the disk', words: 'space free full' },
  { id: 'reel', section: 'storage', name: 'Room for live TV', words: 'rewind pause reel hours buffer budget' },
  { id: 'films', section: 'storage', name: 'Room for movies', words: 'films house cache budget' },
  { id: 'ahead', section: 'storage', name: 'Bringing things in ahead', words: 'background hours night download fetch' },
  {
    id: 'details',
    section: 'storage',
    name: 'Learn more about movies and shows',
    words:
      'details description plot cast actors people background metadata provider night listen language subtitles foreign',
  },
  {
    id: 'closed',
    section: 'screen',
    name: 'Notifications when Tallylamp is closed',
    words: 'push notify reminder alert background phone',
  },
  {
    id: 'keys-programs',
    section: 'programs',
    name: 'Keys for other programs',
    words: 'home assistant api token script automation integration',
  },
  {
    id: 'learned',
    section: 'about',
    name: 'Learning about movies and shows',
    words: 'details progress cast plot background',
  },
  { id: 'padding', section: 'storage', name: 'Recordings start early and run over', words: 'padding dvr minutes late' },
  {
    id: 'record-days',
    section: 'storage',
    name: 'Delete single recordings by themselves',
    words: 'auto delete old recordings days age space',
  },
  {
    id: 'logs',
    section: 'screens',
    name: 'Logs from screens',
    words: 'send log crash debug trouble support app tv file',
  },
  { id: 'away', section: 'storage', name: 'Quality away from home', words: 'remote bandwidth upload mobile kbps' },
  { id: 'log', section: 'log', name: 'Who had the line', words: 'history activity fight' },
  { id: 'export', section: 'data', name: 'Export', words: 'backup save download json' },
  { id: 'import', section: 'data', name: 'Import', words: 'restore backup upload' },
  { id: 'clear', section: 'data', name: 'Clear your history', words: 'delete forget watched privacy' },
  { id: 'kept', section: 'data', name: 'Forget what this screen keeps', words: 'cache offline storage reset' },
  { id: 'version', section: 'about', name: 'Version', words: 'build update' },
  { id: 'curator', section: 'about', name: 'What was tidied up', words: 'curator counts channels duplicates' },
  { id: 'keys', section: 'about', name: 'Keyboard shortcuts', words: 'keys hotkeys help' },
  { id: 'licenses', section: 'about', name: 'Licenses', words: 'open source font credits' },
];

/** Every word typed must start a word of the setting. */
export function find(q: string, adult: boolean): Entry[] {
  const asked = q.toLowerCase().split(/\s+/).filter(Boolean);
  if (!asked.length) return [];
  const may = new Set(SECTIONS.filter((s) => adult || !s.adult).map((s) => s.id));
  return ENTRIES.filter((e) => may.has(e.section))
    .map((e) => {
      const name = e.name.toLowerCase().split(/[^a-z0-9]+/);
      const all = [
        ...name,
        ...(e.words ?? '').split(' '),
        ...(SECTIONS.find((s) => s.id === e.section)
          ?.name.toLowerCase()
          .split(' ') ?? []),
      ];
      const hit = asked.every((w) => all.some((x) => x.startsWith(w)));
      return { e, hit, inName: asked.filter((w) => name.some((x) => x.startsWith(w))).length };
    })
    .filter((x) => x.hit)
    .sort((a, b) => b.inName - a.inName)
    .map((x) => x.e);
}
