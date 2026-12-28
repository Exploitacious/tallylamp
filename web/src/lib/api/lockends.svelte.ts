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

/** Waits for the next end of what is open. */
function watch(): void {
  clearTimeout(timer);
  const l = session.boot?.locks;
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
  if (channels && l.any) drop();
  setTimeout(() => {
    void session.refresh();
    if (channels) resync();
  }, LATE);
}

/** Everything that was answered while it was open goes, and what is on screen is drawn anew from nothing. */
function drop(): void {
  void forgetOthers();
  clearCache();
  finder.found = finder.answers = undefined;
  finder.numbers = [];
  if (finder.words) finder.retry();
  // The page holds on to what it was told. Not the player's: what plays goes on.
  const page = router.page;
  if (router.match?.name === 'watch') return;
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
