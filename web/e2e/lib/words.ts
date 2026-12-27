/**
 * Every word the tests of dangerous things look for, a constant per label, grouped by the page it
 * is on. The labels will be reworded: a spec imports from here and never spells one out, so that a
 * new word is changed in one place. What a spec can find by role and order on the page has no
 * word here.
 */

/** Said on many pages. */
export const common = {
  undo: 'Undo',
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
