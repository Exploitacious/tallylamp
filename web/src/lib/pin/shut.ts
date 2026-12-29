import { session } from '../api';
import { clock } from '../clock.svelte';

/** Whether this device asks for an adult PIN before the household's settings, and none is open or its time is up. */
export function settingsShut(): boolean {
  const l = session.boot?.locks;
  return !!l?.settings && (!l.door || (!!l.doorUntil && l.doorUntil <= clock.now()));
}

/** The same before locked channels. One that asks every time stays shut: what was opened there is a single channel. */
export function channelsShut(): boolean {
  const l = session.boot?.locks;
  return !!l?.any && l.asks && (!l.open || (!!l.until && l.until <= clock.now()));
}
