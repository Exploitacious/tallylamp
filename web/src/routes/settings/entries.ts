/**
 * Every single setting of Settings, so that one field can find them: what is not here cannot be found. A module of its own,
 * with nothing to import, so that the browser test that presses every hit reads the same list.
 */

/**
 * What a setting's row depends on. The search, the pages and the summaries in the list of sections all ask these, so that
 * none offers what another leaves out: facts.svelte.ts says which hold. A row that is there with nothing in it says why,
 * and needs none.
 */
export type Need =
  /** Not a child's profile. */
  | 'adult'
  /** Keys to press: not a screen that is only touched. */
  | 'keyboard'
  /** Not a child's device. */
  | 'ownScreen'
  /** Subtitles in a language of their choosing, not Off or Automatic. */
  | 'ownSubtitles'
  | 'hiddenGroups'
  /** Titles to choose from, genres to leave out, ratings to clear. */
  | 'picks'
  | 'genres'
  | 'ratings'
  /** This device can be locked. */
  | 'locks'
  /** The browser has been asked about notifications, and this screen may have them. */
  | 'push'
  /** A Trakt account is connected. */
  | 'trakt'
  /** Somebody in the household is a child. */
  | 'child'
  /** The server knows where the details of files come from. */
  | 'files'
  /** Title details are being fetched. */
  | 'learned';

/** Which needs hold. What is not known yet is absent. */
export type Facts = Partial<Record<Need, boolean | undefined>>;

/** One setting: where it is, what it is called there, and the other words people use for it. */
export interface Entry {
  id: string;
  section: string;
  name: string;
  words?: string;
  /** All of them hold, or it has no row. */
  needs?: Need[];
}
export const ENTRIES: Entry[] = [
  {
    id: 'trakt-account',
    section: 'trakt',
    name: 'Connect your Trakt account',
    words: 'scrobble history watched watchlist sync',
  },
  {
    id: 'trakt-playing',
    section: 'trakt',
    name: 'Share current playback',
    words: 'scrobble now playing pause live status trakt',
    needs: ['trakt'],
  },
  {
    id: 'trakt-watchlist',
    section: 'trakt',
    name: 'Import my Trakt watchlist',
    words: 'bring in sync saved titles trakt',
    needs: ['trakt'],
  },
  {
    id: 'opensubtitles',
    section: 'online',
    name: 'OpenSubtitles',
    words: 'subtitles captions download search api key account',
  },
  { id: 'trakt-app', section: 'online', name: 'Trakt app', words: "client id secret scrobble house's" },
  { id: 'theme', section: 'you', name: 'Theme', words: 'dark light black oled evening daylight look color appearance' },
  { id: 'density', section: 'you', name: 'Spacing', words: 'density compact comfortable size rows' },
  { id: 'clock', section: 'you', name: '24-hour clock', words: 'time format military am pm' },
  {
    id: 'resume',
    section: 'you',
    name: 'Play last channel at startup',
    words: 'start home launch open on the last channel resume',
  },
  {
    id: 'languages',
    section: 'you',
    name: 'Preferred languages',
    words: 'audio english spanish french dub languages you watch in',
  },
  {
    id: 'follow',
    section: 'you',
    name: 'Languages in browse lists',
    words: 'foreign language hide leave out follow subtitled spoken dubbed english only everything what lists show',
  },
  { id: 'subtitles', section: 'you', name: 'Subtitles', words: 'captions cc closed text' },
  {
    id: 'subtitles-when',
    section: 'you',
    name: 'Show subtitles',
    words: 'captions always foreign language when subtitles are on',
    needs: ['ownSubtitles'],
  },
  {
    id: 'picture',
    section: 'you',
    name: 'Video quality',
    words: '4k hdr uhd full hd 1080p quality data save resolution picture',
  },
  {
    id: 'sound',
    section: 'you',
    name: 'Preferred audio format',
    words: 'surround 5.1 7.1 stereo dolby audio speakers sound',
  },
  { id: 'subtitle-size', section: 'you', name: 'Subtitle size', words: 'captions bigger larger text' },
  { id: 'subtitle-back', section: 'you', name: 'Subtitle background', words: 'captions box outline behind' },
  { id: 'next', section: 'you', name: 'Autoplay next episode', words: 'autoplay auto next binge play the episode' },
  {
    id: 'skip',
    section: 'you',
    name: 'Skip back and skip forward',
    words: 'back ahead forward rewind seconds jump skip buttons',
  },
  {
    id: 'still',
    section: 'you',
    name: 'Inactivity timer',
    words: 'sleep idle ask timeout stop autoplay binge still watching',
  },
  {
    id: 'favs-first',
    section: 'you',
    name: 'Show favorites first in all lists',
    words: 'sort order guide star every list',
  },
  {
    id: 'groups-by',
    section: 'you',
    name: 'Channel group order',
    words: 'groups rail sort guide categories order of the lists',
  },
  {
    id: 'watch-time',
    section: 'you',
    name: 'Reset channel watch time',
    words: 'reset most watched sort history start the watch time over',
  },
  {
    id: 'hidden-lists',
    section: 'you',
    name: 'Hidden groups',
    words: 'groups show again unhide bring back lists you hid',
    needs: ['hiddenGroups'],
  },
  {
    id: 'picker',
    section: 'likes',
    name: 'Choose titles you like',
    words: 'picks recommendations suggestions taste movies shows what do you like',
    needs: ['picks'],
  },
  {
    id: 'watched-genres',
    section: 'likes',
    name: 'Genres you watch',
    words: 'genres history taste picks what the go by',
  },
  {
    id: 'without',
    section: 'likes',
    name: 'Hide genres from recommendations',
    words: 'hide genre horror skip block picks genres to leave out',
    needs: ['genres'],
  },
  {
    id: 'said',
    section: 'likes',
    name: 'Your feedback',
    words: 'thumbs rated liked disliked take back more like this not for me what you said',
  },
  {
    id: 'start-over',
    section: 'likes',
    name: 'Reset feedback',
    words: 'forget reset picks recommendations start over',
    needs: ['ratings'],
  },
  { id: 'name', section: 'screen', name: 'Device name', words: "rename device browser this screen's name" },
  {
    id: 'trust',
    section: 'screen',
    name: 'Who uses this device?',
    words: 'personal shared kid trust pin whose screen this is',
    needs: ['adult'],
  },
  {
    id: 'first',
    section: 'screen',
    name: 'Give this device priority',
    words: 'line priority living room tv this screen always comes first',
    needs: ['adult', 'ownScreen'],
  },
  { id: 'tv', section: 'screen', name: 'TV mode', words: 'remote ten foot large arrows' },
  {
    id: 'still-screen',
    section: 'screen',
    name: 'Inactivity timer on this device',
    words: 'sleep idle ask timeout still watching on this screen',
    needs: ['adult'],
  },
  {
    id: 'private',
    section: 'screen',
    name: 'Private viewing',
    words: 'incognito history hide secret watch privately',
    needs: ['adult', 'ownScreen'],
  },
  {
    id: 'lean',
    section: 'screen',
    name: 'Visual effects',
    words: 'performance slow lag animations shadows weak lean draw less',
  },
  {
    id: 'people',
    section: 'people',
    name: 'Add or edit a profile',
    words: 'profile user pin kid child adult color change a person people parental controls restrict',
  },
  {
    id: 'reach',
    section: 'people',
    name: 'Allowed content',
    words: 'parental control child lock restrict what a kid may see',
    needs: ['child'],
  },
  {
    id: 'screens',
    section: 'screens',
    name: 'Signed-in devices',
    words: 'devices sign out revoke remove first screens that are signed in',
  },
  { id: 'password', section: 'screens', name: 'Household password', words: 'change sign in login secret forgot house' },
  {
    id: 'pair',
    section: 'screens',
    name: 'Pair a new device',
    words: 'pair code qr tv add device let a new screen in',
  },
  {
    id: 'apps',
    section: 'screens',
    name: 'Other TV apps using this connection',
    words: 'names tivimate device living room shield address ip line',
  },
  {
    id: 'many',
    section: 'channels',
    name: 'Edit multiple channels',
    words: 'rename number logo hide lock copy move bulk several epg offset shift change many channels at once',
  },
  { id: 'groups', section: 'channels', name: 'Groups', words: 'categories rename order prefix sort provider lock' },
  {
    id: 'changed',
    section: 'channels',
    name: 'Edited channels',
    words: 'restore original undo reset names channels you changed',
  },
  {
    id: 'bring',
    section: 'channels',
    name: 'Import favorites',
    words: 'import tivimate m3u json move over favorites from another app',
  },
  {
    id: 'pin-time',
    section: 'screen',
    name: 'Remember PIN for',
    words: 'lock parental unlock always ask how long a pin is good for',
    needs: ['adult', 'locks'],
  },
  {
    id: 'pin-start',
    section: 'screen',
    name: 'Require a PIN at startup',
    words: 'lock parental start ask before tallylamp opens',
    needs: ['adult', 'locks'],
  },
  {
    id: 'pin-settings',
    section: 'screen',
    name: 'Require a PIN for household settings',
    words: 'lock parental ask before the house settings',
    needs: ['adult', 'locks'],
  },
  { id: 'numbers', section: 'lineup', name: 'Channel numbers', words: 'provider playlist own' },
  {
    id: 'house-languages',
    section: 'lineup',
    name: 'Default languages',
    words: "default english the house's languages",
  },
  { id: 'countries', section: 'lineup', name: 'Channel regions', words: 'channels lineup usa uk canada countries' },
  {
    id: 'guides-list',
    section: 'guides',
    name: 'Program guides',
    words: 'epg xmltv listings schedule no listings guide data',
  },
  {
    id: 'guides-free',
    section: 'guides',
    name: 'Community guides',
    words: 'epg xmltv public community country add free guides',
  },
  {
    id: 'guides-own',
    section: 'guides',
    name: 'Add a custom guide',
    words: 'epg xmltv address url file add a guide of your own',
  },
  { id: 'city', section: 'lineup', name: 'Local stations', words: 'local stations market affiliate zip your city' },
  {
    id: 'source',
    section: 'connection',
    name: 'Provider server',
    words: 'dispatcharr xtream password url source server address and login',
  },
  {
    id: 'tv-login',
    section: 'connection',
    name: 'TV app priority',
    words: "step aside tivimate stream limit the tv app's login line",
  },
  { id: 'key', section: 'connection', name: 'Dispatcharr API key', words: 'admin token extras who is watching' },
  {
    id: 'files',
    section: 'connection',
    name: 'Media details',
    words: 'copies details picture sound 4k provider login probe what is in the files',
    needs: ['files'],
  },
  {
    id: 'refresh',
    section: 'connection',
    name: 'Refresh channels and movies',
    words: 'refresh sync update reload guide catalog read the lists again',
  },
  { id: 'disk', section: 'storage', name: 'Storage usage', words: 'space free full what is using the disk' },
  {
    id: 'reel',
    section: 'storage',
    name: 'Live TV buffer',
    words: 'rewind pause reel hours buffer budget room for live tv',
  },
  {
    id: 'films',
    section: 'storage',
    name: 'Movie and episode cache',
    words: 'films house cache budget room for movies',
  },
  {
    id: 'ahead',
    section: 'storage',
    name: 'Download upcoming episodes and watchlist titles',
    words: 'background hours night download fetch bringing things in ahead',
  },
  {
    id: 'details',
    section: 'storage',
    name: 'Download title details',
    words:
      'details description plot cast actors people background metadata provider night listen language subtitles foreign learn more about movies and shows',
  },
  {
    id: 'closed',
    section: 'screen',
    name: 'Allow background notifications',
    words: 'push notify reminder alert background phone notifications when tallylamp is closed',
    needs: ['adult', 'push'],
  },
  {
    id: 'keys-programs',
    section: 'programs',
    name: 'API access',
    words: 'home assistant api token script automation integration keys for other programs',
  },
  {
    id: 'learned',
    section: 'about',
    name: 'Title details',
    words: 'details progress cast plot background learning about movies and shows',
    needs: ['learned'],
  },
  {
    id: 'padding',
    section: 'storage',
    name: 'Start early and end late',
    words: 'padding dvr minutes late recordings start recording early stop recording late run over',
  },
  {
    id: 'record-days',
    section: 'storage',
    name: 'Automatically delete one-time recordings',
    words: 'auto delete old recordings days age space single by themselves',
  },
  {
    id: 'logs',
    section: 'screens',
    name: 'Device logs',
    words: 'send log crash debug trouble support app tv file logs from screens',
  },
  {
    id: 'away',
    section: 'storage',
    name: 'Streaming quality away from home',
    words: 'remote bandwidth upload mobile kbps quality away from home',
  },
  { id: 'log', section: 'log', name: 'Streaming activity', words: 'history activity fight who had the line house log' },
  { id: 'export', section: 'data', name: 'Export data', words: 'backup save download json export', needs: ['adult'] },
  {
    id: 'import',
    section: 'data',
    name: 'Restore from backup',
    words: 'restore backup upload import',
    needs: ['adult'],
  },
  {
    id: 'clear',
    section: 'data',
    name: 'Clear viewing history',
    words: 'delete forget watched privacy clear your history',
  },
  {
    id: 'kept',
    section: 'data',
    name: 'Clear local cache',
    words: 'cache offline storage reset forget what this screen keeps',
  },
  { id: 'version', section: 'about', name: 'Version', words: 'build update' },
  {
    id: 'curator',
    section: 'about',
    name: 'Catalog summary',
    words: 'curator counts channels duplicates what was tidied up',
  },
  { id: 'keys', section: 'about', name: 'Keyboard shortcuts', words: 'keys hotkeys help', needs: ['keyboard'] },
  { id: 'licenses', section: 'about', name: 'Open-source licenses', words: 'open source font credits' },
];
