import { tick, untrack } from 'svelte';
import { router } from '../../router';
import { clock } from '../clock.svelte';
import { recover } from '../focus';
import { finder } from '../search/finder.svelte';
import { menu } from '../ui/menu.svelte';
import { clearCache, resync } from './cache.svelte';
import { forgetOthers } from './persist';
import { session } from './stores.svelte';
import type { Locks } from './types';

/**
 * What a PIN holds open on this device has an end, and at that second this device shuts it by its own clock: a server
 * that is slow or away is not waited for. It is asked afterwards. Loaded only where something is open.
 */

/** The server is asked a moment later: its clock may be this far behind ours. */
const LATE = 2000;
/** The clock is looked at again this often: a device may have slept, or the server corrected the time. */
const STEP = 15_000;
let timer: ReturnType<typeof setTimeout> | undefined;

/** A PIN holds channels open here, all of them or one. */
let held = false;
const holds = (l: Locks | undefined): boolean => !!l && (!!l.open || !!l.keyUntil);

/** Waits for the next end of what is open. */
function watch(): void {
  clearTimeout(timer);
  const l = session.boot?.locks;
  // Shut by the server and not by the clock: this device went on to something else, or was locked from another tab.
  if (held && l?.any && l.asks && !holds(l)) drop();
  held = holds(l);
  const ends = [l?.until, l?.keyUntil, l?.doorUntil].filter((t): t is number => !!t);
  if (!l || !ends.length) return;
  const wait = Math.min(...ends) * 1000 - clock.ms();
  if (wait > 0) timer = setTimeout(watch, Math.min(wait, STEP));
  else shut(l);
}

/** A PIN was right: what it opened is known from its own answer, also while everything else is slow. */
export function opened(locks: Locks): void {
  if (session.boot) session.boot = { ...session.boot, locks };
}

function shut(l: Locks): void {
  const now = clock.now();
  const over = (t: number | undefined) => !!t && t <= now;
  const channels = over(l.until) || over(l.keyUntil);
  const left = { ...l };
  if (over(l.until)) {
    left.open = false;
    delete left.until;
  }
  if (over(l.keyUntil)) delete left.keyUntil;
  if (over(l.doorUntil)) {
    left.door = false;
    delete left.doorUntil;
  }
  // Every page, menu and search that goes by the locks reads them from here.
  session.boot = { ...session.boot!, locks: left };
  menu.close();
  held = holds(left); // said here, and not once more when the answer above is seen
  if (channels && l.any) drop();
  setTimeout(() => {
    void session.refresh();
    if (channels) resync();
  }, LATE);
}

/** It tells of a locked channel: the server marks all that is of one and was told here all the same. */
const told = (v: unknown): boolean =>
  !!v && typeof v === 'object' && ((v as { lock?: unknown }).lock === 'open' || Object.values(v).some(told));

/**
 * What was told while it was open goes, at once. The rest stays as it is, and is asked again in place with the others: a
 * page that shows none of it keeps its place, its open sheets and what somebody is typing.
 */
function drop(): void {
  void forgetOthers();
  let shown = false;
  clearCache((answer) => {
    // The lock on a group names nothing that is on.
    if (answer.key.startsWith('scopes')) return false;
    // These say what is on in plain words with no mark to go by, and nothing is typed into them.
    if (answer.key === 'reminders' || answer.key === 'line/log') return true;
    const it = told(answer.peek());
    shown ||= it && answer.watched;
    return it;
  });
  if (told(finder.found) || told(finder.numbers)) {
    finder.found = finder.answers = undefined;
    finder.numbers = [];
    if (finder.words) finder.retry();
  }
  // The page holds on to what it was told, so one that shows some of it is drawn anew. Not the player's: what plays goes on.
  if (!shown || router.match?.name === 'watch') return;
  const page = router.page;
  router.page = null;
  void tick().then(async () => {
    router.page ??= page;
    await tick();
    recover();
  });
}

// Every answer about the locks may move the next end.
$effect.root(() => {
  $effect(() => {
    void session.boot?.locks;
    untrack(watch);
  });
});
document.addEventListener('visibilitychange', () => document.visibilityState === 'visible' && watch());
