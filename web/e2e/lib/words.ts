/**
 * Every word the tests of dangerous things look for, a constant per label, grouped by the page it
 * is on. The labels will be reworded: a spec imports from here and never spells one out, so that a
 * new word is changed in one place. What a spec can find by role and order on the page has no
 * word here.
 */

/** The places of the bar, in app.ts's own words: what every spec presses to get about. */
export const nav = {
  home: 'Home',
  guide: 'Guide',
  events: 'Events',
  movies: 'Movies',
  shows: 'Shows',
  library: 'Library',
} as const;

/** What app.ts looks for on the way to what a spec is about. */
export const frame = {
  search: 'Search',
  bestAnswer: 'Top result',
  /** The player's bar says where in the thing it is. */
  place: /timeline$/i,
  smallPlayer: 'Mini player',
  stop: 'Stop',
};

/** Said on many pages. */
export const common = {
  undo: 'Undo',
  cancel: 'Cancel',
};

/** Library, Recordings. */
export const recordings = {
  /** The part of the page that shows what is being recorded this moment. */
  now: 'Recording now',
  /** The other parts, by their headings. */
  coming: 'Upcoming recordings',
  done: 'Recorded',
  missed: 'Missed',
  stopAndKeep: 'Stop and keep',
  /** The items of one recording's menu. */
  cancel: 'Cancel recording',
  stopAndDelete: 'Stop and delete',
  delete: 'Delete',
  takeOff: 'Remove from list',
  markWatched: 'Mark as watched',
  goesByItself: /^Auto-delete/,
  /** The choices of how long one recording stays, and of what the house does. */
  asTheHouse: 'Use default',
  never: 'Never',
  afterDays: (days: number) => `After ${days} days`,
  /** One show's page. */
  episodes: 'Episodes',
  deleteWatched: /^Delete \d+ watched episode/,
  stopShow: /^Stop recording this (series|time slot)/,
  /** The round buttons of a row, named after what they act on. */
  moreFor: (title: string) => `More for ${title}`,
  takeOffNamed: (title: string) => `Remove ${title} from the list`,
  cancelNamed: (title: string) => new RegExp(`^Cancel ${title},`),
};

/** The page of one channel, the sheet of one program, and the player: everywhere something can be recorded from. */
export const record = {
  onNow: 'On now',
  schedule: 'Schedule',
  /** A button: not yet, and once it is, on now and still to come. */
  record: 'Record',
  recording: 'Stop and delete recording',
  willRecord: 'Cancel recording',
  /** The round button of a row of the schedule. */
  dontRecord: 'Cancel recording',
  more: 'More',
  byTime: /^Schedule a recording/,
  from: 'Start time',
  to: 'End time',
  name: 'Name',
  /** The player's button, before and while it records. */
  recordOrKeep: 'Recording options',
  playerRecording: (title: string) =>
    new RegExp(`^Recording ${title.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')} until \\d`),
};

/** Library, Favorites: the menu of one of a person's own lists, and the sheet that renames it. */
export const lists = {
  moreFor: (name: string) => `More for the list ${name}`,
  rename: 'Rename',
  renaming: 'Rename list',
};

/** Settings, People, and the form for one person. The form's choices are found by their order. */
export const people = {
  newOne: 'New profile',
  name: 'Name',
  setPinFor: (name: string) => `Set PIN for ${name}`,
  /** In the sheet, which is named for the person: the button, and the one that confirms it. */
  remove: 'Delete profile',
  confirmRemove: 'Delete profile',
  keep: 'Keep profile',
};

/** The pad for a PIN, and the settings of this screen. */
export const pin = {
  /** A digit button is named by its digit; only these two are words. */
  lockAgain: 'Lock now',
  askStart: /^Require a PIN at startup/,
  askSettings: /^Require a PIN for household settings/,
};

/** Signing in, letting a new screen in, and Settings, Screens. */
export const screens = {
  housePassword: 'Household password',
  screenName: 'Device name',
  usePhone: 'Sign in with a phone',
  typeInstead: 'Sign in with the password',
  /** The code on a new screen is read out as "Code A B C D E F". */
  codeShown: /^Code ([A-Z] ){5}[A-Z]$/,
  codeField: 'Pairing code',
  newCode: 'Get a new code',
  alwaysFirst: /^Give this device priority/,
  moreFor: (name: string) => `More for ${name}`,
  signItOut: 'Sign out',
  signThisOut: 'Sign out of this device',
  rename: 'Rename',
  name: 'Device name',
  changePassword: 'Change household password',
  oldPassword: 'Current password',
  newPassword: 'New password',
  signOthersOut: /^Sign out all other devices/,
};

/** Settings, Connection: the server the channels come from. */
export const connection = {
  address: /Provider URL/,
  username: 'Username',
  password: 'Password',
  tvUsername: 'TV app username',
  tvPassword: 'TV app password',
  key: 'Dispatcharr API key',
};

/** The first run. Its steps and their choices are found by their order. */
export const setup = {
  token: 'Setup token',
  address: /server URL$/,
  username: 'Username',
  password: 'Password',
  yourName: 'Your name',
  newPassword: 'Household password',
  skip: 'Skip remaining steps',
};

/** The player's own buttons, the settings about it, and the sheet about who has the line. */
export const player = {
  more: 'More',
  sleepTimer: /^Sleep timer/,
  off: 'Off',
  minutes15: '15 minutes',
  backToPicture: 'Return to player',
  /** Still watching, in Appearance and playback and on This device. */
  hours2: 'After 2 hours',
  never: 'Never',
  asEach: 'Use profile setting',
};

export const house = {
  /** The lamp in the bar. */
  lamp: /Open Activity$/,
  sheet: 'Activity',
  stopIt: 'Stop stream',
  playHere: 'Play here',
  control: (screen: string) => `Control ${screen}`,
  stop: 'Stop',
  move: /^Play .+ there$/,
};

/** Reminders, a game's sheet, and the ways out when something is wrong. */
export const notices = {
  /** The button on a reminder that has come. */
  watch: 'Watch',
  remindMe: 'Remind me',
  /** The button once a reminder is set, and once a recording is: it says what a press does. */
  reminderSet: 'Cancel reminder',
  willRecord: 'Cancel recording',
  lost: /Can't reach Tallylamp/,
};

/** A program of which only a stretch is booked, by hand, under a name of its own. */
export const stretch = {
  mark: /Part will be recorded/,
  will: (title: string) => new RegExp(`“${title}” will record .+ of this\\.`),
  cancel: (title: string) => `Cancel “${title}”`,
  canceled: (title: string) => new RegExp(`^Canceled “${title}”, .+\\.$`),
  /** What the guide's reader says of a booking of more than the program. */
  whole: (title: string) => new RegExp(`“${title}” will record .+ to .+\\.`),
  /** The reader itself, under or beside the guide. */
  reader: 'About the program',
  more: 'More',
};
