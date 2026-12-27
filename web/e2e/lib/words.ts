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
  bestAnswer: 'Best answer',
  /** The player's bar says where in the thing it is. */
  place: /^place/i,
  smallPlayer: 'Small player',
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
  coming: 'Next recordings',
  done: 'Recorded',
  missed: 'Missed',
  stopAndKeep: 'Stop and keep',
  /** The items of one recording's menu. */
  cancel: 'Cancel this recording',
  stopAndDelete: 'Stop and delete',
  delete: 'Delete',
  takeOff: 'Take off the list',
  markWatched: 'Mark as watched',
  goesByItself: /^Delete by itself/,
  /** The choices of how long one recording stays, and of what the house does. */
  asTheHouse: 'As the house does',
  never: 'Never',
  afterDays: (days: number) => `After ${days} days`,
  /** One show's page. */
  episodes: 'Episodes',
  deleteWatched: /^Delete \d+ watched episode/,
  stopShow: /^Stop recording this show/,
  /** The round buttons of a row, named after what they act on. */
  moreFor: (title: string) => `More for ${title}`,
  takeOffNamed: (title: string) => `Take ${title} off the list`,
  cancelNamed: (title: string) => new RegExp(`^Cancel ${title},`),
};

/** The page of one channel, the sheet of one program, and the player: everywhere something can be recorded from. */
export const record = {
  onNow: 'On now',
  schedule: 'Schedule',
  /** A button: not yet, and once it is. */
  record: 'Record',
  recording: 'Recording',
  willRecord: 'Will record',
  /** The round button of a row of the schedule. */
  dontRecord: "Don't record",
  more: 'More',
  byTime: /^Record by time/,
  from: 'From',
  to: 'To',
  name: 'Name',
  /** The player's button, before and while it records. */
  recordOrKeep: 'Record or keep',
  playerRecording: (title: string) => `Recording ${title}`,
};

/** Library, Favorites: the menu of one of a person's own lists, and the sheet that renames it. */
export const lists = {
  moreFor: (name: string) => `More for the list ${name}`,
  rename: 'Rename',
  renaming: 'Rename the list',
};

/** Settings, People, and the form for one person. The form's choices are found by their order. */
export const people = {
  newOne: 'Someone new',
  name: 'Name',
  setPinFor: (name: string) => `Set one for ${name}`,
  remove: (name: string) => `Remove ${name}`,
  confirmRemove: (name: string) => `Yes, remove ${name}`,
  keep: 'Keep them',
};

/** The pad for a PIN, and the settings of this screen. */
export const pin = {
  /** A digit button is named by its digit; only these two are words. */
  lockAgain: 'Lock again now',
  askStart: /^Ask before Tallylamp opens here/,
  askSettings: /^Ask before the house's settings/,
};

/** Signing in, letting a new screen in, and Settings, Screens. */
export const screens = {
  housePassword: 'House password',
  screenName: 'What to call this screen',
  usePhone: "Use a phone that's already in",
  typeInstead: 'Type the house password instead',
  /** The code on a new screen is read out as "Code A B C D E F". */
  codeShown: /^Code ([A-Z] ){5}[A-Z]$/,
  codeField: 'The code on the new screen',
  newCode: 'Show a new code',
  alwaysFirst: /^Always comes first/,
  moreFor: (name: string) => `More for ${name}`,
  signItOut: 'Sign it out',
  signThisOut: 'Sign this one out',
  rename: 'Rename',
  name: 'Name',
  changePassword: 'Change the house password',
  oldPassword: 'The password now',
  newPassword: 'The new one',
  signOthersOut: /^Sign all other screens out/,
};

/** Settings, Connection: the server the channels come from. */
export const connection = {
  address: /Address/,
  username: 'Username',
  password: 'Password',
  tvUsername: "TV app's username",
  tvPassword: "TV app's password",
  key: 'Dispatcharr API key',
};

/** The first run. Its steps and their choices are found by their order. */
export const setup = {
  token: 'Setup token',
  address: /^Address of your/,
  username: 'Username',
  password: 'Password',
  yourName: 'Your name',
  newPassword: 'A password for the house',
  skip: 'Skip the rest',
};

/** The player's own buttons, the settings about it, and the sheet about who has the line. */
export const player = {
  more: 'More',
  sleepTimer: /^Sleep timer/,
  off: 'Off',
  minutes15: '15 minutes',
  backToPicture: 'Back to the picture',
  /** Still watching, in Look and playing and on This screen. */
  hours2: 'After 2 hours',
  never: 'Never',
  asEach: 'As each person chose',
};

export const house = {
  /** The lamp in the bar. */
  lamp: /What the house is watching$/,
  sheet: 'In the house',
  stopIt: 'Stop it',
  playHere: 'Play here',
  control: (screen: string) => `Control ${screen}`,
  stop: 'Stop',
  move: /^Move /,
};

/** Reminders, a game's sheet, and the ways out when something is wrong. */
export const notices = {
  /** The button on a reminder that has come. */
  watch: 'Watch',
  remindMe: 'Remind me',
  reminderSet: 'Reminder set',
  willRecord: 'Will record',
  lost: /Can't reach Tallylamp/,
};
